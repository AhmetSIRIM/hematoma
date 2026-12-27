# hematoma

A command line tool that finds memory leaks in Android heap dumps, written in
[Blood](https://github.com/anomalyco/blood). It aims to give the same answers as
[Shark](https://square.github.io/leakcanary/shark/), LeakCanary's own tool, with less time and memory.

```sh
blood build -o hematoma
./hematoma leaking app.hprof   # lists the objects that should be gone
./hematoma summary app.hprof   # counts what is in the heap dump
```

It does not say yet what keeps a leaking object in memory. The list has the id and the class of each object:

```
Leaking objects: 2
12d368b8 com.example.leakcanary.MainActivity
12d3a040 android.app.ContextImpl
```

The exit code is 0 when all is well, 1 when the file cannot be read or something in it is broken, and 2 for wrong
usage. An object that Shark cannot judge, such as a view without a context, stops hematoma too, with a message that
says what is wrong with it.

## How it is built

- `hprof/` reads a heap dump once, from front to back, into an index with a small number for every object,
  class and name. Texts, and the values of instances and arrays, stay in the file and are read when they are
  needed. The values of static fields are kept in memory.
- `heap/` reads the objects on top of that index: classes, fields, elements and strings.
- `leaks/` knows the classes of Android and LeakCanary, and has a table of rules that tell when an object is leaking.
- `inspect/` tells what a leak report says about an object, such as why it should be gone, and collects facts about
  the app and the device. No command uses it yet, but `compare/label-probe` prints all of it for the comparison
  with Shark.
- `paths/` finds the shortest path from a GC root to each leaking object, and how much memory the objects on it keep.
  It has Shark's table of references to ignore and of known leaks in libraries. No command uses it yet, but
  `compare/probe` prints its paths for the comparison with Shark.
- The folder above them holds the commands.

A heap dump is untrusted input, so every length in it is checked before it is used.

## Differences from Shark

- Files of 4 GiB or more are refused, because positions are kept in 32 bits to save memory.
- Ids of 1 or 2 bytes are refused. No known runtime writes them, and Shark's index does not support them either.
- A dump where the parents of a class lead back to it is refused. Shark would follow them forever. So is a class
  with thousands of parents, which no real app has.
- For a path of many thousands of objects, or strings nested that deep, Shark runs out of stack. `paths/` gives the
  answer.

These hold for `inspect/`:

- For an anonymous class that only implements an interface, Shark asks the Java runtime in which it runs itself, which
  does not know the classes of the app. hematoma reads the interface from the dump, and says nothing when the dump
  does not have it.
- The metadata has no `Stats`, which tell how Shark read the file.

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

## License

MIT, see `LICENSE`. The rules that tell when an object is leaking, and the table of known references with its descriptions,
come from Shark, which is under the Apache License 2.0, see `licenses/shark.txt`.
