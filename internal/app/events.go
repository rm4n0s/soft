package app

// Event is what an operation reports while it runs: a Stage or an Output.
type Event interface{ event() }

// StageName names a stage of an operation.
type StageName string

// The stages of operations (docs/SPEC.md §13).
const (
	Resolving  StageName = "resolving"
	Building   StageName = "building"
	Reading    StageName = "reading"
	Installing StageName = "installing"
	// Signing is an APK being signed with the Android key (docs/SPEC.md §21.4).
	Signing  StageName = "signing"
	Removing StageName = "removing"
	Done     StageName = "done"
	Failed   StageName = "failed"
)

// Stage says that an operation reached a stage for a subject: an argument or a program.
type Stage struct {
	// Subject is the argument or the program's name.
	Subject string
	// Stage is the stage reached.
	Stage StageName
}

// Output is a line the Go command printed, already made safe to show.
type Output struct {
	// Subject is the argument or the program's name the Go command runs for.
	Subject string
	// Line is the line.
	Line string
}

func (Stage) event()  {}
func (Output) event() {}

// Progress receives the events of an operation, on the operation's goroutine. It may be nil.
type Progress func(Event)

// emit gives an event to a Progress that may be nil.
func (p Progress) emit(e Event) {
	if p != nil {
		p(e)
	}
}

// output returns the gotool.Output that turns the Go command's lines into Output events.
func (p Progress) output(subject string) func(string) {
	return func(line string) { p.emit(Output{Subject: subject, Line: line}) }
}
