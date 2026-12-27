# hematoma

A command line tool that finds memory leaks in Android heap dumps, written in
[Blood](https://github.com/anomalyco/blood). It aims to give the same answers as
[Shark](https://square.github.io/leakcanary/shark/), LeakCanary's own tool, with less time and memory.

```sh
blood build -o hematoma
./hematoma analyze app.hprof   # prints the leaks and what keeps them in memory
./hematoma leaking app.hprof   # lists the objects that should be gone
./hematoma summary app.hprof   # counts what is in the heap dump
./hematoma --version           # prints the version
```

`analyze` prints the report of LeakCanary: the leaks of the app, the known leaks of Android and libraries, the leaking
objects that nothing holds, and facts about the app and the device. This is one leak from such a report. The references
that are likely causes are underlined:

```
211038 bytes retained by leaking objects
Signature: 6bf18730720141e9c09162afb4f4a8a228f9e810
┬───
│ GC Root: System class
│
├─ android.os.AsyncTask class
│    Leaking: NO (a class is never leaking)
│    ↓ static AsyncTask.SERIAL_EXECUTOR
│                       ~~~~~~~~~~~~~~~
├─ android.os.AsyncTask$SerialExecutor instance
│    Leaking: UNKNOWN
│    Retaining 100 B in 3 objects
│    ↓ AsyncTask$SerialExecutor.mActive
│                               ~~~~~~~
├─ android.os.AsyncTask$SerialExecutor$1 instance
│    Leaking: UNKNOWN
│    Retaining 16 B in 1 objects
│    ↓ AsyncTask$SerialExecutor$1.val$r
│                                 ~~~~~
├─ android.os.AsyncTask$3 instance
│    Leaking: UNKNOWN
│    Retaining 32 B in 1 objects
│    Anonymous subclass of java.util.concurrent.FutureTask
│    ↓ AsyncTask$3.this$0
│                  ~~~~~~
├─ com.example.leakcanary.MainActivity$2 instance
│    Leaking: UNKNOWN
│    Retaining 211.1 kB in 989 objects
│    Anonymous subclass of android.os.AsyncTask
│    this$0 instance of com.example.leakcanary.MainActivity with mDestroyed = true
│    ↓ MainActivity$2.this$0
│                     ~~~~~~
╰→ com.example.leakcanary.MainActivity instance
     Leaking: YES (ObjectWatcher was watching this and Activity#mDestroyed is true)
     Retaining 211.0 kB in 986 objects
     key = 0e8d40d7-8302-4493-93d5-962a4c176089
     mApplication instance of com.example.leakcanary.ExampleApplication
     mBase instance of android.app.ContextImpl
```

- `--json` prints the whole result as JSON for other programs. `report/JSON.md` describes each field.
- `--fail-on-leaks` makes the exit code tell whether the app has leaks, for example on a build server.
- `--color auto|always|never` sets the colours. By default they are only for terminals, and only when `NO_COLOR` is not
  set.

`leaking` prints the id and the class of each object, here for the same heap dump. The first one is the leak above:

```
Leaking objects: 26
12d368b8 com.example.leakcanary.MainActivity
12d36b48 com.android.internal.policy.PhoneWindow
12d36d08 android.app.ContextImpl
...
```

The exit code is 0 when the work is done, with leaks or without. It is 1 only with `--fail-on-leaks`, when the app has
leaks; library leaks and objects that nothing holds do not count. It is 2 for wrong usage and for any failure, such as a
file that cannot be read. A failure is one line on standard error, and a report that cannot be made prints nothing on
standard output. An object that Shark cannot judge, such as a view without a context, stops hematoma too, with a message
that says what is wrong with it.

## How it is built

- `hprof/` reads a heap dump once, from front to back, into an index with a small number for every object,
  class and name. Texts, and the values of instances and arrays, stay in the file and are read when they are
  needed. The values of static fields are kept in memory.
- `heap/` reads the objects on top of that index: classes, fields, elements and strings.
- `leaks/` knows the classes of Android and LeakCanary, and has a table of rules that tell when an object is leaking.
- `inspect/` tells what a report says about an object, such as why it should be gone, and collects facts about the app
  and the device.
- `paths/` finds the shortest path from a GC root to each leaking object, and how much memory the objects on it keep.
  It has Shark's table of references to ignore and of known leaks in libraries.
- `report/` puts the traces with the same cause together and writes the text and the JSON.
- The folder above them holds the commands.

A heap dump is untrusted input, so every length in it is checked before it is used.

## Differences from Shark

- Files of 4 GiB or more are refused, because positions are kept in 32 bits to save memory.
- Ids of 1 or 2 bytes are refused. No known runtime writes them, and Shark's index does not support them either.
- A dump where the parents of a class lead back to it is refused. Shark would follow them forever. So is a class
  with thousands of parents, which no real app has.
- For a path of many thousands of objects, or strings nested that deep, Shark runs out of stack. `paths/` gives the
  answer.

These hold for the report of `analyze`:

- It has no statistics of the run, no times and no path of the file, only the name of the file.
- Control characters from the heap dump, and characters that change the direction of a text, are shown as codes such
  as `\u001b`. They could otherwise change what a terminal shows. Line breaks and tabs stay, as in Shark, only in
  three texts that an app can write as it likes: the tag of a fragment, the title of a window, and the description of
  an object that LeakCanary watches. In all other texts from the heap dump, such as the name of a class, a field or a
  thread, they are codes too, because they could look like another part of the report. `leaking` shows codes for all
  of them.
- Sizes always have a dot, as in `211.0 kB`. In Shark this depends on the language of the computer.
- When `inspect/` or `paths/` fails for one object, there is no report at all.
- A report of more than 4 GiB is refused, and so is one with more than 256 MiB of different texts.
- In the JSON, numbers of bytes are exact. The text shows them in 32 bits like Shark, so a sum of 2 GiB or more can look
  negative there.
- For an anonymous class that only implements an interface, Shark asks the Java runtime in which it runs itself, which
  does not know the classes of the app. hematoma reads the interface from the dump, and says nothing when the dump
  does not have it.

The rest matters only for dumps that no known runtime writes:

- Some broken records are read differently, so one of the two may refuse a dump that the other reads: heap info
  in a dump with 8-byte ids, class names in a record of the wrong length, instance fields of an unknown type, and
  instances or arrays of 2 GiB or more.
- A dump that names a class but holds none, or that has an instance of a class with the id 0, is read. Shark fails.
- When two instances share an id, each is judged by its own fields. Shark can read the fields of the first twice.
- When the parents of a view lead back to it, `inspect/` fails for that view. Shark would follow them forever.
- `inspect/` fails for an object with more than 64 MiB of different text to print. Text that comes again for the same
  object does not count. But after 1 GiB of text in a dump that is read and not printed, such as repeats, it fails for
  all objects that follow. The names of all databases may take 64 MiB.
- When a class has a name in the dump but no record of its own, Shark can still print that name for an object of the
  class. `inspect/` fails there, and `paths/` does for an array of such a class.
- When a map, a message queue or a list of new activities leads back to itself, `paths/` ends it there. Shark would
  follow it forever.
- `paths/` fails for a dump whose collections share their entries so much that following them takes many more steps
  than the file has room for references. Shark follows them all, which can take very long. The limit grows with the
  size of the file, and real dumps stay far below it.
- In a desktop dump, a class name that mixes `/` and `.` is not taken for the Android class of that name.

## Comparing and measuring

Both tools run in the root of the repository. They need Go, Blood, Java 17 and macOS or Linux, and `compare/fetch.sh`
downloads the sample heap dumps and Shark.

```sh
compare/fetch.sh && go run ./cmd/compare         # checks that hematoma and Shark print the same
compare/fetch.sh 2.14 && go run ./cmd/measure    # prints a table of time and memory against Shark
```

`cmd/measure` wants a quiet machine and a committed tree, and takes `-h` for its options.

## License

MIT, see `LICENSE`. The rules that tell when an object is leaking, the table of known references and the texts of the
report come from Shark, which is under the Apache License 2.0, see `licenses/shark.txt`.
