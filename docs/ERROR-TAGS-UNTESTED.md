# Error Tags without a test

Every error Tag has a test that asserts its route (CLAUDE.md "Definition of done"). The Tags listed here are the only exceptions: failures that a test cannot make happen. `scripts/error-tags.sh --untested` leaves them out, and a test of `internal/archtest` fails when a Tag is listed here although a test asserts it. One line per Tag, as "- `Tag`: reason".

- `StoreDriverFailed`: `sql.Open` fails only for a driver that is not registered, and the store registers it by its import
- `StoreTablesReadFailed`: counting the tables of `sqlite_master` fails only when the query of `user_version` just before it on the same connection did not, which needs a broken disk
- `StoreProgramsReadFailed`: an error after the last row of a query that started needs the disk to fail in the middle of a read
- `StoreFilesScanFailed`: both columns of `files` are `TEXT NOT NULL` in a `STRICT` table, so they always scan into strings
- `StoreFilesReadFailed`: an error after the last row of a query that started needs the disk to fail in the middle of a read
- `StoreSettingsScanFailed`: both columns of `settings` are `TEXT NOT NULL` in a `STRICT` table, so they always scan into strings
- `StoreSettingsReadFailed`: an error after the last row of a query that started needs the disk to fail in the middle of a read
- `StoreCommitFailed`: the transaction holds the write lock from its start (`BEGIN IMMEDIATE`), so its commit fails only when the disk does
- `StoreCloseFailed`: closing a SQLite connection that has no statement open does not fail
- `AppExecutableUnknown`: `os.Executable` fails on Linux only when `/proc/self/exe` cannot be read, which a test of an ordinary process cannot cause
- `ProxyZipFailed`: writing an entry of a zip into a `bytes.Buffer` does not fail
- `ProxyZipCloseFailed`: closing a zip whose writer is a `bytes.Buffer` does not fail
- `SoftJSONFailed`: `json.MarshalIndent` of the list holds only strings, booleans and slices of strings, which always encode
- `SoftSearchJSONFailed`: the results as JSON hold only strings, numbers, booleans and slices and pointers of them, which always encode
- `InstanceChmodFailed`: `chmod` of a socket that the program has just made in its own folder does not fail
- `InstanceCloseFailed`: closing a Unix listener that is open does not fail, and `Close` closes it once
- `InstanceDeadlineFailed`: setting the deadline of a Unix connection that was just made does not fail
- `KeyringPromptWatchFailed`: adding a match rule on a bus that has just answered the session's call fails only when the bus goes away between the two calls
- `SoftKeyAskFailed`: writing the question for the key to standard error happens only on a terminal, which a test does not have
- `SoftKeyEchoFailed`: turning the echo of a terminal off fails only on a terminal that refuses it after it gave its settings, which a test does not have
- `StoreReportsReadFailed`: an error after the last row of a query that started needs the disk to fail in the middle of a read
- `StoreAndroidAppsReadFailed`: an error after the last row of a query that started needs the disk to fail in the middle of a read
- `StoreAndroidDeviceRowInvalid`: `device` and `model` are `TEXT NOT NULL` in a `STRICT` table, and `max(updated_at)` of a group of such rows is one of them, so they always scan into strings
- `StoreAndroidDevicesReadFailed`: an error after the last row of a query that started needs the disk to fail in the middle of a read
- `ReviewEncodeFailed`: `json.Marshal` of a report holds only strings, numbers and lists of them, which always encode
- `SettingEncodeFailed`: `json.Marshal` of a string, which always encodes
- `SigningKeyGenerateFailed`: since Go 1.26, `rsa.GenerateKey` takes its random bytes from the system whatever reader it is given, and fails for 3072 bits only when the system has none, when Go crashes instead
- `SigningKeyMarshalFailed`: `x509.MarshalPKCS8PrivateKey` of an RSA key Go just made does not fail
- `SigningCertCreateFailed`: `x509.CreateCertificate` of a template Soft fills, signed by the RSA key Go just made, does not fail
- `AndroidModuleInfoFailed`: a file of the module's folder whose information cannot be read just after the folder was listed needs the file to go away in between
- `AndroidCopyWriteFailed`: writing into a file Soft just made in its own work folder fails only when the disk does
- `AndroidKeyWriteFailed`: writing a file into the folder of mode 0700 that Soft just made fails only when the disk does
- `AndroidKeyRemoveFailed`: removing files Soft wrote into its own folder of mode 0700 fails only when the disk does
- `AndroidIconWriteFailed`: writing a file into the work folder Soft just made fails only when the disk does
