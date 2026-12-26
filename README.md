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
- The folder above them holds the commands.

A heap dump is untrusted input, so every length in it is checked before it is used.

## Differences from Shark

- Files of 4 GiB or more are refused, because positions are kept in 32 bits to save memory.
- Ids of 1 or 2 bytes are refused. No known runtime writes them, and Shark's index does not support them either.
- A dump where the parents of a class lead back to it is refused. Shark would follow them forever. So is a class
  with thousands of parents, which no real app has.

The rest matters only for dumps that no known runtime writes:

- Some broken records are read differently, so one of the two may refuse a dump that the other reads: heap info
  in a dump with 8-byte ids, class names in a record of the wrong length, instance fields of an unknown type, and
  instances or arrays of 2 GiB or more.
- A dump that names a class but holds none, or that has an instance of a class with the id 0, is read. Shark fails.
- When two instances share an id, each is judged by its own fields. Shark can read the fields of the first twice.
- In a desktop dump, a class name that mixes `/` and `.` is not taken for the Android class of that name.

## License

MIT, see `LICENSE`. The rules that tell when an object is leaking come from Shark, which is under the Apache License 2.0,
see `licenses/shark.txt`.
