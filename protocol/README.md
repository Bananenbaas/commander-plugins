# The protocol package

The plugin's side of Commander's plugin protocol 1: one JSON object per line,
over the plugin's standard input and output. Commander's `docs/PLUGINS.md`
describes the messages; this page says how the package behaves.

## Order

Make one `Conn`, send the hello, read with `Next` until it returns an error
other than `ErrBadLine`, and end then.

- Nothing else may write to standard output: Commander stops a plugin that writes
  a line that is not a JSON object. Use `Log` for messages.
- Commander closes the input when it wants the plugin gone and kills it 2 seconds
  after it decided to. Messages that were still waiting come before `io.EOF`, so
  do not hold up `Next` with slow work.

## Reading

- `Next` is for one goroutine. It may wait while others write.
- When `Next` returns no error, exactly one field of `Message` is set.
- `ErrBadLine` is for one line: not a JSON object with one key, a known message
  with content of the wrong type, or a line over 64 KiB. The next line can still
  be read. The error never holds the line, so it is safe to log.
- Every other error is final and comes back on every later call. `io.EOF` means
  that Commander closed the input.
- The fields of `Press` and `ActionCall` can be empty or name something the
  plugin does not have. Look the id up before using it.
- `Button` is `<device>/<game profile>/<place>`.
- `Unknown` holds the kind of a message that this package does not know. A newer
  Commander may send those: ignore them.

## Writing

`SendHello`, `Send`, `Fail` and `Log` are safe for concurrent use.

They can block while Commander does not read, and one blocked call holds up the
others. Neither they nor `Next` can be canceled, so never wait for them without a
limit when the plugin ends.

### The hello

- An id is 1 to 64 letters `a` to `z`, `A` to `Z`, digits, `-` and `_`, and comes
  once per list. `ValidID` checks the form. For any other id `SendHello` returns
  an error that says which one; test for it with `errors.Is(err, ErrBadID)`.
- `SendHello` fills in the protocol.
- `Group`, `Examples`, `Set`, `Choice`, `Relative`, `Confirm` and `Warning` are
  for Commander's menu and may stay empty: an empty field isn't written. A
  Commander that doesn't know them skips them.
- An action with `Confirm` is dangerous. Offer and carry it out only when
  `Features` of Commander's hello holds `confirm`: another Commander runs it at
  one tap. `SendHello` doesn't check this. `Features` is empty when Commander
  sends none, or something other than a list.
- A later hello replaces the lists. Commander forgets the values and signals that
  are no longer in them.

### Values and signals

- `Send` writes everything in one go, signals first. Commander still handles it
  line by line.
- The ids must be in the hello; `Send` does not check that, and Commander ignores
  others.
- Each `Value` replaces the one before as a whole: without a `Color` the button
  gets its own color back.
- `Color` is `#rrggbb`. `Picture` is the path of a PNG inside the plugin's folder;
  when Commander refuses it, the value stays as it was.
- `Symbol` is the name of a white symbol for this value, without `.png`:
  `gear-down` stands for `symbols/gear-down.png` in the plugin's folder. It goes
  with `Text`, and a button without it shows its own icon again. A Commander that
  doesn't know it shows only the text.
- An empty `Text` clears a value. A value with a `Picture` is sent without text
  and symbol.

### Failed actions

- `Fail` tells Commander that an action it sent didn't work, so that it can show
  that on the button. Call it once for each press, as soon as you know, and within
  10 seconds. Don't call it when the action worked.
- `ID` is the id that came in `ActionCall`. For an id that isn't valid, `Fail`
  returns `ErrBadID`.
- `Reason` may stay empty. It only goes to Commander's log.
- A Commander that doesn't know the message ignores it, with one line in its log.

### Log lines

- `Log` returns `false` without an error for a line over the limit of 100 per
  10 seconds. The next line that gets through is preceded by one that says how
  many were dropped; that one counts too.
- `true` means that the line was written, not that Commander kept it.

### Errors

- `ErrBadID` and `ErrLineTooLong` leave the connection usable: nothing was
  written. When one line of a `Send` is over 64 KiB, none of its lines is written.
- Any other error is final and comes back on every later call. Part of a line may
  be out, and Commander would read the next line as the rest of it. So do not make
  a new `Conn` on the same output: end the plugin.

## Limits

Texts are cut at 64 characters, a warning, a reason and a log line at 200, and only the
first 20 examples of an entry are written. Commander
then removes control characters and outer spaces. A byte that is not valid UTF-8
arrives as `�`: send valid UTF-8.
