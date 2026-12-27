// Java, because Shark's library, the reference that hematoma is compared with, is Java bytecode.

import java.io.File;
import java.io.FileOutputStream;
import java.io.FileDescriptor;
import java.io.PrintStream;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.Iterator;
import java.util.List;
import java.util.Map;
import java.util.regex.Pattern;
import shark.AndroidMetadataExtractor;
import shark.AndroidObjectInspectors;
import shark.CloseableHeapGraph;
import shark.HeapField;
import shark.HeapObject;
import shark.HeapObject.HeapClass;
import shark.HeapObject.HeapInstance;
import shark.HeapObject.HeapObjectArray;
import shark.HeapValue;
import shark.HprofHeapGraph;
import shark.HprofIndex;
import shark.KeyedWeakReferenceFinder;
import shark.ObjectInspector;
import shark.ObjectInspectors;
import shark.ObjectReporter;

/**
 * Prints what Shark's inspectors say about every object of heap dumps, and the metadata.
 *
 * <p>The program in compare/label-probe prints the same with hematoma. For an anonymous class that
 * extends Object, Shark asks its own JVM which interface it implements. That answer is left out, and
 * the one that the heap dump gives is printed in its place, as hematoma does.
 *
 * <p>Usage: java -cp "SHARK_CLI/lib/*" compare/LabelOracle.java FILE...
 */
public class LabelOracle {

  private static final Pattern ANONYMOUS = Pattern.compile("^.+\\$\\d+$");

  public static void main(String[] args) throws Exception {
    if (args.length == 0) {
      System.err.println("usage: LabelOracle FILE...");
      System.exit(2);
    }
    boolean failed = false;
    try (PrintStream out = new PrintStream(
        new FileOutputStream(FileDescriptor.out), false, StandardCharsets.UTF_8)) {
      for (String arg : args) {
        File file = new File(arg);
        out.print("# " + file.getName() + "\n");
        try (CloseableHeapGraph graph = HprofHeapGraph.Companion.openHeapGraph(
            file, null, HprofIndex.Companion.defaultIndexedGcRootTags())) {
          print(graph, out);
        } catch (Throwable why) {
          System.err.println(file + ": " + why);
          failed = true;
        }
      }
    }
    System.exit(failed ? 1 : 0);
  }

  private static void print(CloseableHeapGraph graph, PrintStream out) {
    int cleared;
    try {
      cleared = retainedYetCleared(graph);
    } catch (Throwable why) {
      out.print("everything fails\n");
      return;
    }
    try {
      Map<String, String> metadata = AndroidMetadataExtractor.INSTANCE.extractMetadata(graph);
      metadata.forEach((key, value) -> out.print(key + ": " + value + "\n"));
      if (cleared > 0) {
        out.print("Count of retained yet cleared: " + cleared + " KeyedWeakReference instances\n");
      }
    } catch (Throwable why) {
      out.print("metadata fails\n");
    }
    List<ObjectInspector> inspectors = AndroidObjectInspectors.Companion.getAppDefaults();
    for (Iterator<HeapObject> it = graph.getObjects().iterator(); it.hasNext(); ) {
      HeapObject object = it.next();
      ObjectReporter reporter = new ObjectReporter(object);
      try {
        for (ObjectInspector inspector : inspectors) {
          if (inspector == ObjectInspectors.ANONYMOUS_CLASS && dependsOnJvm(object)) {
            String label = labelFromDump(((HeapInstance) object).getInstanceClass());
            if (label != null) {
              reporter.getLabels().add(label);
            }
          } else {
            inspector.inspect(reporter);
          }
        }
      } catch (Throwable why) {
        out.print(object.getObjectId() + " fails\n");
        continue;
      }
      if (reporter.getLabels().isEmpty() && reporter.getLeakingReasons().isEmpty()
          && reporter.getNotLeakingReasons().isEmpty()) {
        continue;
      }
      out.print(object.getObjectId() + "\n");
      reporter.getLabels().forEach(text -> out.print("  label: " + text + "\n"));
      reporter.getLeakingReasons().forEach(text -> out.print("  leaking: " + text + "\n"));
      reporter.getNotLeakingReasons().forEach(text -> out.print("  not leaking: " + text + "\n"));
    }
  }

  /** Counts like HeapAnalyzer.analyze(), whose finder is not public in Kotlin. */
  private static int retainedYetCleared(CloseableHeapGraph graph) throws Exception {
    var find = java.util.Arrays.stream(KeyedWeakReferenceFinder.class.getMethods())
        .filter(method -> method.getName().startsWith("findKeyedWeakReferences"))
        .findFirst().orElseThrow();
    int count = 0;
    for (Object reference : (List<?>) find.invoke(KeyedWeakReferenceFinder.INSTANCE, graph)) {
      Class<?> type = reference.getClass();
      boolean isRetained = (Boolean) type.getMethod("isRetained").invoke(reference);
      boolean hasReferent = (Boolean) type.getMethod("getHasReferent").invoke(reference);
      if (isRetained && !hasReferent) {
        count++;
      }
    }
    return count;
  }

  private static boolean dependsOnJvm(HeapObject object) {
    if (!(object instanceof HeapInstance)) {
      return false;
    }
    HeapClass type = ((HeapInstance) object).getInstanceClass();
    return ANONYMOUS.matcher(type.getName()).matches() && type.getSuperclass() != null
        && type.getSuperclass().getName().equals("java.lang.Object");
  }

  /** The first interface that the class declares, from the hidden fields that Android writes. */
  private static String labelFromDump(HeapClass type) {
    List<HeapClass> interfaces = interfaces(type);
    if (interfaces == null) {
      return null;
    }
    if (interfaces.isEmpty()) {
      return "Anonymous subclass of java.lang.Object";
    }
    HeapClass first = null;
    for (int i = 0; i < interfaces.size(); i++) {
      List<HeapClass> parents = interfaces(interfaces.get(i));
      if (ids(parents == null ? List.of() : parents).equals(ids(interfaces.subList(0, i)))) {
        first = interfaces.get(i);
      }
    }
    return first == null ? null : "Anonymous class implementing " + first.getName();
  }

  private static List<Long> ids(List<HeapClass> classes) {
    return classes.stream().map(HeapClass::getObjectId).toList();
  }

  /**
   * Null when the heap dump does not tell them, or when one of them is not a class with a name.
   * Shark does not look for them, so whatever is wrong with them must not count as its failure.
   */
  private static List<HeapClass> interfaces(HeapClass type) {
    try {
      return readInterfaces(type);
    } catch (RuntimeException why) {
      return null;
    }
  }

  private static List<HeapClass> readInterfaces(HeapClass type) {
    HeapField field = type.readStaticField("$class$ifTable");
    if (field == null || !field.getValue().isNonNullReference()) {
      return null;
    }
    HeapObject table = field.getValue().getAsObject();
    if (!(table instanceof HeapObjectArray)) {
      return null;
    }
    List<HeapClass> found = new ArrayList<>();
    int i = 0;
    for (Iterator<HeapValue> it = ((HeapObjectArray) table).readElements().iterator();
        it.hasNext(); i++) {
      HeapValue value = it.next();
      // The methods of each interface follow it.
      if (i % 2 == 0) {
        HeapObject element = value.getAsObject();
        if (!(element instanceof HeapClass)) {
          return null;
        }
        // Fails when the class has no name.
        ((HeapClass) element).getName();
        found.add((HeapClass) element);
      }
    }
    return found;
  }
}
