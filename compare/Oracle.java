// Java, because Shark's library, the reference that hematoma is compared with, is Java bytecode.

import java.io.File;
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import java.util.TreeMap;
import shark.AndroidObjectInspectors;
import shark.CloseableHeapGraph;
import shark.FilteringLeakingObjectFinder;
import shark.GcRoot;
import shark.HeapObject;
import shark.HprofHeapGraph;
import shark.HprofIndex;

/**
 * Prints what Shark finds in heap dumps.
 *
 * <p>Usage: java -cp "SHARK_CLI/lib/*" compare/Oracle.java summary|leaking FILE...
 */
public class Oracle {

  /** The GC root kinds, in the order Shark's GcRoot.kt declares them. */
  private static final List<String> ROOT_KINDS = List.of(
      "Unknown", "JniGlobal", "JniLocal", "JavaFrame", "NativeStack", "StickyClass",
      "ThreadBlock", "MonitorUsed", "ThreadObject", "ReferenceCleanup", "VmInternal",
      "JniMonitor", "InternedString", "Finalizing", "Debugger", "Unreachable");

  public static void main(String[] args) throws Exception {
    if (args.length < 2 || !(args[0].equals("summary") || args[0].equals("leaking"))) {
      System.err.println("usage: Oracle summary|leaking FILE...");
      System.exit(2);
    }
    for (int i = 1; i < args.length; i++) {
      try (CloseableHeapGraph graph = open(new File(args[i]))) {
        if (args[0].equals("summary")) {
          summary(graph);
        } else {
          leaking(graph);
        }
      }
    }
  }

  /** Opens a heap dump with the defaults of Shark's openHeapGraph(). */
  private static CloseableHeapGraph open(File file) {
    return HprofHeapGraph.Companion.openHeapGraph(
        file, null, HprofIndex.Companion.defaultIndexedGcRootTags());
  }

  private static void summary(CloseableHeapGraph graph) {
    System.out.println("Classes: " + graph.getClassCount());
    System.out.println("Instances: " + graph.getInstanceCount());
    System.out.println("Object arrays: " + graph.getObjectArrayCount());
    System.out.println("Primitive arrays: " + graph.getPrimitiveArrayCount());
    System.out.println("GC roots: " + graph.getGcRoots().size());
    Map<String, Integer> counts = new HashMap<>();
    for (GcRoot root : graph.getGcRoots()) {
      String kind = root.getClass().getSimpleName();
      if (!ROOT_KINDS.contains(kind)) {
        throw new IllegalStateException("unknown GC root kind: " + kind);
      }
      counts.merge(kind, 1, Integer::sum);
    }
    for (String kind : ROOT_KINDS) {
      if (counts.containsKey(kind)) {
        System.out.println("  " + kind + ": " + counts.get(kind));
      }
    }
  }

  private static void leaking(CloseableHeapGraph graph) {
    FilteringLeakingObjectFinder finder = new FilteringLeakingObjectFinder(
        AndroidObjectInspectors.Companion.getAppLeakingObjectFilters());
    // Shark sign-extends 4-byte ids into a long; the mask restores the id as the file holds it.
    long mask = graph.getIdentifierByteSize() == 4 ? 0xffffffffL : -1L;
    Map<Long, String> names = new TreeMap<>(Long::compareUnsigned);
    for (long id : finder.findLeakingObjectIds(graph)) {
      names.put(id & mask, className(graph.findObjectById(id)));
    }
    System.out.println("Leaking objects: " + names.size());
    names.forEach((id, name) -> System.out.println(Long.toHexString(id) + " " + name));
  }

  private static String className(HeapObject object) {
    if (object instanceof HeapObject.HeapClass) {
      return ((HeapObject.HeapClass) object).getName();
    }
    if (object instanceof HeapObject.HeapInstance) {
      return ((HeapObject.HeapInstance) object).getInstanceClassName();
    }
    if (object instanceof HeapObject.HeapObjectArray) {
      return ((HeapObject.HeapObjectArray) object).getArrayClassName();
    }
    return ((HeapObject.HeapPrimitiveArray) object).getArrayClassName();
  }
}
