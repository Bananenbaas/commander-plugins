# The protocol package

The plugin's side of Commander's plugin protocol 1: one JSON object per line,
over the plugin's standard input and output. Commander's `docs/PLUGINS.md`
describes the messages; this page says how the package behaves.

## Order

Make one `Conn`, send the hello, read with `Next` until it returns an error
other than `ErrBadLine`, and end then. Commander closes the input when it wants
the plugin gone; the plugin has 2 seconds.

## Reading

- `Next` is for one goroutine. It may wait while others write.
- `ErrBadLine` is for one line: not a JSON object with one key, a known message
  with content of the wrong type, or a line over 64 KiB. The next line can still
  be read. The error never holds the line, so it is safe to log.
- Every other error is final and comes back on every later call. `io.EOF` means
  that Commander closed the input.
- The fields of `Press` and `ActionCall` can be empty or name something the
  plugin does not have. Look the id up before using it.
- `Unknown` holds the kind of a message that this package does not know. A newer
  Commander may send those: ignore them.

## Writing

- `SendHello`, `Send` and `Log` are safe for concurrent use.
- They block while Commander does not read, and one blocked call holds up the
  others. Neither they nor `Next` can be canceled, so never wait for them without
  a limit when the plugin ends.
- `ErrBadID` and `ErrLineTooLong` leave the connection usable: nothing was
  written. Any other error is final and comes back on every later call.
- `Send` writes signals and values in one go, signals first. The ids must be in
  the hello; `Send` does not check that, and Commander ignores others.
- An empty `Text` clears a value. A value with a `Picture` is sent without text.
- `Log` returns `false` without an error for a line over the limit of 100 per
  10 seconds. The next line that gets through is preceded by one that says how
  many were dropped.
- Text of values and names is cut at 64 characters, a log line at 200. Commander
  also removes control characters, invalid UTF-8 and outer spaces.
