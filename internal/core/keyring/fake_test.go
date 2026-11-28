package keyring

import (
	"bufio"
	"context"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/rm4n0s/soft/internal/core/storage"
)

// privateBus starts a session bus of the test's own, whose configuration starts no service, and
// returns its address. It is stopped when the test ends. The test is skipped without dbus-daemon.
func privateBus(t *testing.T) string {
	t.Helper()
	daemon, err := exec.LookPath("dbus-daemon")
	if err != nil {
		t.Skip("dbus-daemon is not installed")
	}
	dir := t.TempDir()
	config := filepath.Join(dir, "bus.conf")
	if err := os.WriteFile(config, []byte(`<busconfig><type>session</type><listen>unix:dir=`+escapeAddressValue(dir)+`</listen>`+
		`<auth>EXTERNAL</auth><policy context="default"><allow send_destination="*" eavesdrop="true"/><allow eavesdrop="true"/>`+
		`<allow own="*"/></policy></busconfig>`), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(daemon, "--config-file="+config, "--nofork", "--print-address=1")
	cmd.Env = []string{"PATH=" + os.Getenv("PATH")}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		_ = cmd.Wait()
	})
	lines := bufio.NewScanner(out)
	if !lines.Scan() {
		_ = cmd.Wait()
		t.Fatalf("dbus-daemon printed no address: %s", stderr.String())
	}
	return strings.TrimSpace(lines.Text())
}

// escapeAddressValue escapes a value of a D-Bus address: every byte but those that never need it
// is written %XX, so that a folder with a comma or an equals sign stays one value.
func escapeAddressValue(value string) string {
	var b strings.Builder
	for i := 0; i < len(value); i++ {
		c := value[i]
		if c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || strings.IndexByte("-_/.\\*", c) >= 0 {
			b.WriteByte(c)
			continue
		}
		b.WriteString("%" + strconv.FormatUint(uint64(c)>>4, 16) + strconv.FormatUint(uint64(c)&15, 16))
	}
	return b.String()
}

// fakeItem is an item of the fake collection.
type fakeItem struct {
	attrs map[string]string
	label string
	value []byte
}

// fakeSecrets is a Secret Service with one collection, "login", aliased "default". What its
// fields say is what it does; the test changes them under mu.
type fakeSecrets struct {
	conn *dbus.Conn

	// exportMu makes the exports one at a time: godbus's Export is not safe for concurrent use.
	exportMu sync.Mutex

	mu sync.Mutex
	// locked says that the collection is locked: items are found as locked, and reading or
	// writing them fails until a prompt unlocks it.
	locked bool
	// dismiss says that a prompt is dismissed; hang, that it never completes; badAnswer, that its
	// Completed signal says something Soft cannot read.
	dismiss, hang, badAnswer bool
	// noAlias says that there is no default collection.
	noAlias bool
	// fail names methods that answer with an error.
	fail map[string]bool
	// items are the items, by path.
	items map[dbus.ObjectPath]*fakeItem
	// calls are the methods called, in order.
	calls []string
	next  int
}

const fakeCollection dbus.ObjectPath = "/org/freedesktop/secrets/collection/login"

// newFake starts a private bus with a fake Secret Service on it and returns the service and a
// keyring that talks to it.
func newFake(t *testing.T) (*fakeSecrets, Keyring) {
	t.Helper()
	address := privateBus(t)
	conn, err := dbus.Connect(address)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	f := &fakeSecrets{conn: conn, fail: map[string]bool{}, items: map[dbus.ObjectPath]*fakeItem{}}
	if err := conn.Export(fakeService{f}, servicePath, ifaceService); err != nil {
		t.Fatal(err)
	}
	if err := conn.Export(fakeCollectionObject{f}, fakeCollection, ifaceCollection); err != nil {
		t.Fatal(err)
	}
	reply, err := conn.RequestName(serviceName, dbus.NameFlagDoNotQueue)
	if err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
		t.Fatalf("RequestName: %v, %v", reply, err)
	}
	return f, New(storage.Env{"DBUS_SESSION_BUS_ADDRESS": address})
}

// export exports an object on the fake's connection, one export at a time.
func (f *fakeSecrets) export(v any, path dbus.ObjectPath, iface string) error {
	f.exportMu.Lock()
	defer f.exportMu.Unlock()
	return f.conn.Export(v, path, iface)
}

// called records a call and says whether it is to fail.
func (f *fakeSecrets) called(method string) *dbus.Error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, method)
	if f.fail[method] {
		return dbus.MakeFailedError(os.ErrPermission)
	}
	return nil
}

// set changes the fake under its lock.
func (f *fakeSecrets) set(change func(f *fakeSecrets)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	change(f)
}

// callList returns the calls made so far.
func (f *fakeSecrets) callList() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.calls...)
}

// newPath returns a new object path under the service.
func (f *fakeSecrets) newPath(kind string) dbus.ObjectPath {
	f.next++
	return dbus.ObjectPath("/org/freedesktop/secrets/" + kind + "/" + strconv.Itoa(f.next))
}

// isLocked is the error of an object that is locked.
func isLocked() *dbus.Error {
	return dbus.NewError("org.freedesktop.Secret.Error.IsLocked", []any{"the collection is locked"})
}

// fakeService is the service's own object.
type fakeService struct{ f *fakeSecrets }

func (s fakeService) OpenSession(algorithm string, _ dbus.Variant) (dbus.Variant, dbus.ObjectPath, *dbus.Error) {
	if err := s.f.called("OpenSession"); err != nil {
		return dbus.MakeVariant(""), noObject, err
	}
	if algorithm != "plain" {
		return dbus.MakeVariant(""), noObject, dbus.NewError("org.freedesktop.DBus.Error.NotSupported", nil)
	}
	s.f.mu.Lock()
	path := s.f.newPath("session")
	s.f.mu.Unlock()
	if err := s.f.export(fakeSession(s), path, ifaceSession); err != nil {
		return dbus.MakeVariant(""), noObject, dbus.MakeFailedError(err)
	}
	return dbus.MakeVariant(""), path, nil
}

func (s fakeService) SearchItems(attrs map[string]string) ([]dbus.ObjectPath, []dbus.ObjectPath, *dbus.Error) {
	if err := s.f.called("SearchItems"); err != nil {
		return nil, nil, err
	}
	s.f.mu.Lock()
	defer s.f.mu.Unlock()
	found := []dbus.ObjectPath{}
	for path, item := range s.f.items {
		match := true
		for k, v := range attrs {
			if item.attrs[k] != v {
				match = false
			}
		}
		if match {
			found = append(found, path)
		}
	}
	if s.f.locked {
		return []dbus.ObjectPath{}, found, nil
	}
	return found, []dbus.ObjectPath{}, nil
}

func (s fakeService) Unlock(objects []dbus.ObjectPath) ([]dbus.ObjectPath, dbus.ObjectPath, *dbus.Error) {
	if err := s.f.called("Unlock"); err != nil {
		return nil, noObject, err
	}
	s.f.mu.Lock()
	defer s.f.mu.Unlock()
	if !s.f.locked {
		return objects, noObject, nil
	}
	path := s.f.newPath("prompt")
	if err := s.f.export(fakePrompt{f: s.f, path: path, objects: objects}, path, ifacePrompt); err != nil {
		return nil, noObject, dbus.MakeFailedError(err)
	}
	return []dbus.ObjectPath{}, path, nil
}

func (s fakeService) ReadAlias(name string) (dbus.ObjectPath, *dbus.Error) {
	if err := s.f.called("ReadAlias"); err != nil {
		return noObject, err
	}
	s.f.mu.Lock()
	defer s.f.mu.Unlock()
	if name != "default" || s.f.noAlias {
		return noObject, nil
	}
	return fakeCollection, nil
}

// fakeSession is a session of the service.
type fakeSession struct{ f *fakeSecrets }

func (s fakeSession) Close() *dbus.Error {
	return s.f.called("Close")
}

// fakePrompt is a prompt that unlocks the collection, unless the fake dismisses it.
type fakePrompt struct {
	f       *fakeSecrets
	path    dbus.ObjectPath
	objects []dbus.ObjectPath
}

func (p fakePrompt) Prompt(string) *dbus.Error {
	if err := p.f.called("Prompt"); err != nil {
		return err
	}
	p.f.mu.Lock()
	dismiss, hang, bad := p.f.dismiss, p.f.hang, p.f.badAnswer
	if !dismiss && !hang {
		p.f.locked = false
	}
	p.f.mu.Unlock()
	if hang {
		return nil
	}
	go func() {
		// After the answer to Prompt, as a desktop would: the user takes a moment.
		time.Sleep(10 * time.Millisecond)
		if bad {
			_ = p.f.conn.Emit(p.path, ifacePrompt+".Completed", "yes")
			return
		}
		_ = p.f.conn.Emit(p.path, ifacePrompt+".Completed", dismiss, dbus.MakeVariant(p.objects))
	}()
	return nil
}

// Dismiss records that Soft dismissed the prompt.
func (p fakePrompt) Dismiss() *dbus.Error {
	return p.f.called("Dismiss")
}

// fakeCollectionObject is the collection.
type fakeCollectionObject struct{ f *fakeSecrets }

func (c fakeCollectionObject) CreateItem(props map[string]dbus.Variant, sec secret, replace bool) (dbus.ObjectPath, dbus.ObjectPath, *dbus.Error) {
	if err := c.f.called("CreateItem"); err != nil {
		return noObject, noObject, err
	}
	c.f.mu.Lock()
	defer c.f.mu.Unlock()
	if c.f.locked {
		return noObject, noObject, isLocked()
	}
	attrs, _ := props[propAttributes].Value().(map[string]string)
	itemLabel, _ := props[propLabel].Value().(string)
	item := &fakeItem{attrs: attrs, label: itemLabel, value: sec.Value}
	if replace {
		for path, old := range c.f.items {
			if maps.Equal(old.attrs, attrs) { // the Secret Service replaces the item of the same attributes
				c.f.items[path] = item
				return path, noObject, nil
			}
		}
	}
	path := c.f.newPath("collection/login")
	if err := c.f.export(fakeItemObject{f: c.f, path: path}, path, ifaceItem); err != nil {
		return noObject, noObject, dbus.MakeFailedError(err)
	}
	c.f.items[path] = item
	return path, noObject, nil
}

// fakeItemObject is an item.
type fakeItemObject struct {
	f    *fakeSecrets
	path dbus.ObjectPath
}

func (i fakeItemObject) GetSecret(session dbus.ObjectPath) (secret, *dbus.Error) {
	if err := i.f.called("GetSecret"); err != nil {
		return secret{}, err
	}
	i.f.mu.Lock()
	defer i.f.mu.Unlock()
	if i.f.locked {
		return secret{}, isLocked()
	}
	item, ok := i.f.items[i.path]
	if !ok {
		return secret{}, dbus.NewError("org.freedesktop.Secret.Error.NoSuchObject", nil)
	}
	return secret{Session: session, Parameters: []byte{}, Value: item.value, ContentType: "text/plain"}, nil
}

func (i fakeItemObject) Delete() (dbus.ObjectPath, *dbus.Error) {
	if err := i.f.called("Delete"); err != nil {
		return noObject, err
	}
	i.f.mu.Lock()
	defer i.f.mu.Unlock()
	if i.f.locked {
		return noObject, isLocked()
	}
	delete(i.f.items, i.path)
	return noObject, nil
}

// put stores an item directly, as another program would have.
func (f *fakeSecrets) put(t *testing.T, value string) {
	t.Helper()
	f.putItem(t, ClaudeKey, value)
}

// putItem stores a secret of an item as another program could have, without Soft's checks.
func (f *fakeSecrets) putItem(t *testing.T, item Item, value string) {
	t.Helper()
	f.mu.Lock()
	path := f.newPath("collection/login")
	f.items[path] = &fakeItem{attrs: item.attributes(), label: item.label, value: []byte(value)}
	f.mu.Unlock()
	if err := f.export(fakeItemObject{f: f, path: path}, path, ifaceItem); err != nil {
		t.Fatal(err)
	}
}

// ctxFor returns a context for a test that ends with it, bounded so that a hang fails the test.
func ctxFor(t *testing.T) context.Context {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.Cleanup(cancel)
	return ctx
}
