import java.io.IOException;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.Comparator;
import java.util.List;
import java.util.concurrent.TimeUnit;
import java.util.stream.Stream;
import javax.tools.ToolProvider;

/**
 * Writes a heap dump of about the given size that has one memory leak, as Shark and hematoma see it.
 *
 * <p>Compiles the example app in compare/jvm-dump, starts it in a JVM of its own, and the app dumps
 * that JVM and no other. The app gets no environment variables and neutral folders.
 *
 * <p>A dump still holds data of this machine, such as the path of the JDK: do not publish one.
 *
 * <p>Usage, from the repository root: java compare/JvmDump.java MEGABYTES FILE.hprof
 */
public class JvmDump {

  private static final Path SOURCES = Path.of("compare", "jvm-dump");
  private static final String DUMP = "app.hprof";

  // Both guarded by the class, so that a stop never deletes the folder while it is still written to
  // or moved from, and never misses an app that is starting.
  private static Process app;
  private static boolean stopped;

  public static void main(String[] args) throws IOException, InterruptedException {
    if (args.length != 2) {
      System.err.println("usage: java compare/JvmDump.java MEGABYTES FILE.hprof");
      System.exit(2);
    }
    Path file = Path.of(args[1]).toAbsolutePath();
    // Not java.io.tmpdir, whose path can tell who runs this.
    Path folder = Files.createTempDirectory(Path.of("/tmp"), "jvm-dump");
    // Runs however this JVM ends, short of being killed: the folder can hold a large dump.
    Runtime.getRuntime().addShutdownHook(new Thread(() -> stopAndDelete(folder)));
    int exitCode = compileAndStart(folder, args[0]);
    if (exitCode == 0) {
      exitCode = app.waitFor();
    }
    if (exitCode == 0) {
      move(folder.resolve(DUMP), file);
    }
    System.exit(exitCode);
  }

  /** Starts the app, which writes DUMP into the folder. Returns what failed, or 0. */
  private static synchronized int compileAndStart(Path folder, String megabytes) throws IOException {
    if (stopped) {
      return 1;
    }
    List<String> javac = new ArrayList<>(List.of("-d", folder.toString()));
    try (Stream<Path> sources = Files.walk(SOURCES)) {
      sources.map(Path::toString).filter(path -> path.endsWith(".java")).sorted().forEach(javac::add);
    }
    int compiled = ToolProvider.getSystemJavaCompiler()
        .run(null, null, null, javac.toArray(String[]::new));
    if (compiled != 0) {
      return compiled;
    }
    String java = Path.of(System.getProperty("java.home"), "bin", "java").toString();
    // Everything that the app knows ends up in the dump, so its paths are relative.
    ProcessBuilder builder = new ProcessBuilder(
            java, "-Xmx4g", "-Duser.name=app", "-Duser.home=.", "-Djava.io.tmpdir=.",
            "-Djava.library.path=.", "-Duser.timezone=UTC", "-Duser.language=en", "-Duser.country=US",
            "-cp", ".", "com.example.notes.NotesApp", megabytes, DUMP)
        .directory(folder.toFile())
        .inheritIO();
    builder.environment().clear();
    app = builder.start();
    return 0;
  }

  private static synchronized void move(Path dump, Path file) throws IOException {
    if (!stopped) {
      Files.move(dump, file);
      System.out.println(file);
    }
  }

  private static synchronized void stopAndDelete(Path folder) {
    stopped = true;
    try {
      // An app that is writing its dump may not hear the request to stop.
      if (app != null && app.isAlive()) {
        app.destroy();
        if (!app.waitFor(5, TimeUnit.SECONDS)) {
          app.destroyForcibly().waitFor();
        }
      }
      try (Stream<Path> paths = Files.walk(folder)) {
        for (Path path : paths.sorted(Comparator.reverseOrder()).toArray(Path[]::new)) {
          Files.delete(path);
        }
      }
    } catch (IOException | InterruptedException why) {
      System.err.println("JvmDump: " + folder + " is left behind: " + why);
    }
  }
}
