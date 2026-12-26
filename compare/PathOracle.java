// Java, because Shark's library, the reference that hematoma is compared with, is Java bytecode.

import androidx.collection.LongLongMap;
import androidx.collection.MutableLongSet;
import java.io.File;
import java.io.IOException;
import java.lang.reflect.InvocationTargetException;
import java.lang.reflect.Method;
import java.util.ArrayList;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Set;
import kotlin.Pair;
import kotlin.sequences.SequencesKt;
import shark.AndroidBuildMirror;
import shark.AndroidObjectInspectors;
import shark.AndroidObjectSizeCalculator;
import shark.AndroidReferenceMatchers;
import shark.AndroidReferenceReaderFactory;
import shark.CloseableHeapGraph;
import shark.FilteringLeakingObjectFinder;
import shark.GcRootReference;
import shark.HeapObject;
import shark.HprofHeapGraph;
import shark.HprofIndex;
import shark.LibraryLeakReferenceMatcher;
import shark.MatchingGcRootProvider;
import shark.PathFindingResults;
import shark.PrioritizingShortestPathFinder;
import shark.RealLeakTracerFactory;
import shark.Reference;
import shark.ReferenceMatcher;
import shark.ReferenceReader;
import shark.internal.ReferencePathNode;

/**
 * Prints the paths that Shark finds to leaking objects, in the format of compare/probe.
 *
 * <p>Usage: java -cp "SHARK_CLI/lib/*" compare/PathOracle.java [--visits] [--every N] [--any-build]
 * FILE...
 *
 * <p>With --visits it also prints each object that the search finds, in order and with its
 * dominator. With --every N it takes each Nth object for a leaking one, because only heap dumps
 * of apps have real ones. With --any-build a heap dump that does not come from Android counts as
 * one of SDK 0, and without it such a heap dump fails.
 */
public class PathOracle {

  public static void main(String[] args) throws Exception {
    boolean withVisits = false;
    boolean anyBuild = false;
    int every = 0;
    int next = 0;
    while (next < args.length && args[next].startsWith("--")) {
      if (args[next].equals("--visits")) {
        withVisits = true;
      } else if (args[next].equals("--any-build")) {
        anyBuild = true;
      } else if (args[next].equals("--every") && next + 1 < args.length) {
        next++;
        every = Integer.parseInt(args[next]);
      } else {
        next = args.length;
      }
      next++;
    }
    if (next >= args.length) {
      System.err.println("usage: PathOracle [--visits] [--every N] [--any-build] FILE...");
      System.exit(2);
    }
    for (; next < args.length; next++) {
      System.out.println("Heap dump: " + new File(args[next]).getName());
      StringBuilder out = new StringBuilder();
      try (CloseableHeapGraph graph = HprofHeapGraph.Companion.openHeapGraph(
          new File(args[next]), null, HprofIndex.Companion.defaultIndexedGcRootTags())) {
        new PathOracle(graph, out).print(withVisits, every, anyBuild);
        System.out.print(out);
      } catch (RuntimeException | IOException | StackOverflowError e) {
        // A string that contains itself makes Shark run out of stack.
        System.out.println("Failed");
        System.err.println(args[next] + ": " + e.toString().lines().findFirst().orElse(""));
      }
    }
  }

  private final CloseableHeapGraph graph;
  private final StringBuilder out;
  /** Every object that the search reaches, in the order in which it does. */
  private final Set<Long> reached = new LinkedHashSet<>();

  private PathOracle(CloseableHeapGraph graph, StringBuilder out) {
    this.graph = graph;
    this.out = out;
  }

  private void print(boolean withVisits, int every, boolean anyBuild) throws Exception {
    if (anyBuild && graph.findClassByName("android.os.Build") == null) {
      // Shark looks here before it reads the version of Android from the heap dump.
      graph.getContext().getOrPut(
          AndroidBuildMirror.class.getName(), () -> new AndroidBuildMirror("", 0, ""));
    }
    List<ReferenceMatcher> matchers = AndroidReferenceMatchers.getAppDefaults();
    ReferenceReader<HeapObject> reader =
        new AndroidReferenceReaderFactory(matchers).createFor(graph);
    MatchingGcRootProvider roots = new MatchingGcRootProvider(matchers);

    PrioritizingShortestPathFinder.Factory finders = new PrioritizingShortestPathFinder.Factory(
        event -> {},
        heapGraph -> source -> SequencesKt.map(reader.read(source), this::note),
        heapGraph -> SequencesKt.map(roots.provideGcRoots(heapGraph), this::note),
        true);
    Set<Long> leaking = every > 0 ? eachNth(every) : leakingObjects();
    PathFindingResults results =
        finders.createFor(graph).findShortestPathsFromGcRoots(leaking);

    if (withVisits) {
      for (long id : reached) {
        out.append("visit @").append(id)
            .append(" below @").append(results.getDominatorTree().get(id)).append('\n');
      }
    }
    List<?> paths = withoutRepeats(results.getPathsToLeakingObjects());
    List<List<ReferencePathNode>> nodes = new ArrayList<>();
    MutableLongSet onPaths = new MutableLongSet(16);
    for (Object path : paths) {
      nodes.add(nodesOf(path));
      for (ReferencePathNode node : nodes.get(nodes.size() - 1)) {
        onPaths.add(node.getObjectId());
      }
    }
    LongLongMap sizes = results.getDominatorTree().computeRetainedSizes(
        onPaths, new AndroidObjectSizeCalculator(graph)::computeSize);

    out.append("Paths: ").append(paths.size()).append('\n');
    for (int i = 0; i < paths.size(); i++) {
      printPath(paths.get(i), nodes.get(i), sizes);
    }
    Set<Long> unreachable = new LinkedHashSet<>(leaking);
    for (ReferencePathNode node : results.getPathsToLeakingObjects()) {
      unreachable.remove(node.getObjectId());
    }
    out.append("Unreachable objects: ").append(unreachable.size()).append('\n');
    for (long id : unreachable) {
      out.append('@').append(id).append('\n');
    }
  }

  private Reference note(Reference reference) {
    // Shark skips references to null only after they are read.
    if (reference.getValueObjectId() != 0) {
      reached.add(reference.getValueObjectId());
    }
    return reference;
  }

  private GcRootReference note(GcRootReference root) {
    reached.add(root.getGcRoot().getId());
    return root;
  }

  private Set<Long> leakingObjects() {
    return new FilteringLeakingObjectFinder(
        AndroidObjectInspectors.Companion.getAppLeakingObjectFilters()).findLeakingObjectIds(graph);
  }

  private Set<Long> eachNth(int every) {
    Set<Long> chosen = new LinkedHashSet<>();
    int i = 0;
    for (HeapObject object : (Iterable<HeapObject>) () -> graph.getObjects().iterator()) {
      if (i % every == 0) {
        chosen.add(object.getObjectId());
      }
      i++;
    }
    return chosen;
  }

  /** Calls the private step of Shark that drops paths through other leaking objects. */
  private static List<?> withoutRepeats(List<ReferencePathNode> found) throws Exception {
    RealLeakTracerFactory factory =
        new RealLeakTracerFactory(heapGraph -> null, List.of(), event -> {});
    Method method =
        RealLeakTracerFactory.class.getDeclaredMethod("deduplicateShortestPaths", List.class);
    method.setAccessible(true);
    try {
      return (List<?>) method.invoke(factory, found);
    } catch (InvocationTargetException e) {
      throw new RuntimeException(e.getCause());
    }
  }

  private static List<ReferencePathNode> nodesOf(Object path) throws Exception {
    List<ReferencePathNode> nodes = new ArrayList<>();
    nodes.add((ReferencePathNode) call(path, "getRoot"));
    for (Object step : (List<?>) call(path, "getChildPathWithDetails")) {
      nodes.add((ReferencePathNode) ((Pair<?, ?>) step).getFirst());
    }
    return nodes;
  }

  private void printPath(Object path, List<ReferencePathNode> nodes, LongLongMap sizes)
      throws Exception {
    ReferencePathNode.RootNode root = (ReferencePathNode.RootNode) nodes.get(0);
    LibraryLeakReferenceMatcher matcher =
        root instanceof ReferencePathNode.RootNode.LibraryLeakRootNode
            ? ((ReferencePathNode.RootNode.LibraryLeakRootNode) root).getMatcher() : null;
    out.append("Root ").append(root.getGcRoot().getClass().getSimpleName());
    printObject(root.getObjectId(), matcher, sizes);
    for (Object step : (List<?>) call(path, "getChildPathWithDetails")) {
      Pair<?, ?> pair = (Pair<?, ?>) step;
      Reference.LazyDetails details = (Reference.LazyDetails) pair.getSecond();
      String declaring =
          graph.findObjectById(details.getLocationClassObjectId()).getAsClass().getName();
      out.append("  ").append(details.getLocationType()).append(' ')
          .append(declaring).append(' ').append(details.getName());
      printObject(
          ((ReferencePathNode) pair.getFirst()).getObjectId(),
          details.getMatchedLibraryLeak(),
          sizes);
    }
  }

  private void printObject(long id, LibraryLeakReferenceMatcher matcher, LongLongMap sizes) {
    long size = sizes.get(id);
    out.append(" to @").append(id)
        .append(", ").append((int) (size >> 32)).append(" bytes in ").append((int) size);
    if (matcher != null) {
      out.append(", known as ").append(matcher.getPattern())
          .append(": ").append(matcher.getDescription());
    }
    out.append('\n');
  }

  private static Object call(Object target, String method) throws Exception {
    Method found = target.getClass().getDeclaredMethod(method);
    found.setAccessible(true);
    return found.invoke(target);
  }
}
