import com.sun.management.HotSpotDiagnosticMXBean;
import java.io.IOException;
import java.lang.management.ManagementFactory;
import java.nio.file.Path;
import java.util.ArrayDeque;
import java.util.ArrayList;
import java.util.HashMap;
import java.util.LinkedList;
import java.util.List;
import java.util.Map;
import java.util.Random;
import java.util.concurrent.CountDownLatch;

/**
 * Builds a heap of about the given size and dumps the JVM it runs in, and no other, to an hprof file.
 *
 * <p>Usage: java -Xmx4g compare/JvmDump.java MEGABYTES FILE.hprof
 */
public class JvmDump {

  private static final long SEED = 42;
  private static final int THREADS = 16;

  /** The number of bundles that adds about one megabyte to the dump file. */
  private static final int BUNDLES_PER_MEGABYTE = 175;

  /** Everything reachable from here ends up in the dump. */
  private static final List<Bundle> BUNDLES = new ArrayList<>();

  private static final Map<String, Node> NODES_BY_NAME = new HashMap<>();
  private static final ArrayDeque<Node> RECENT = new ArrayDeque<>();

  enum Color { RED, GREEN, BLUE }

  static final class Node {
    final String name;
    final Color color;
    Node parent;
    Node sibling;
    final long weight;

    Node(String name, Color color, long weight) {
      this.name = name;
      this.color = color;
      this.weight = weight;
    }
  }

  static final class Bundle {
    final Map<Integer, String> labels = new HashMap<>();
    final LinkedList<Node> chain = new LinkedList<>();
    final List<Object> mixed = new ArrayList<>();
    final Object[] table = new Object[32];
    int[] ints;
    long[] longs;
    char[] chars;
    double[] doubles;
    byte[] bytes;
  }

  public static void main(String[] args) throws IOException, InterruptedException {
    if (args.length != 2) {
      System.err.println("usage: JvmDump MEGABYTES FILE.hprof");
      System.exit(2);
    }
    int megabytes = Integer.parseInt(args[0]);
    Random random = new Random(SEED);
    for (int i = 0; i < megabytes * BUNDLES_PER_MEGABYTE; i++) {
      BUNDLES.add(bundle(i, random));
    }
    startThreads();
    Path file = Path.of(args[1]).toAbsolutePath();
    ManagementFactory.getPlatformMXBean(HotSpotDiagnosticMXBean.class)
        .dumpHeap(file.toString(), true);
    System.out.println(file);
  }

  private static Bundle bundle(int index, Random random) {
    Bundle bundle = new Bundle();
    Node previous = null;
    for (int i = 0; i < 12; i++) {
      Node node = new Node("node-" + index + "-" + i, Color.values()[random.nextInt(3)],
          random.nextLong());
      node.parent = previous;
      if (previous != null) {
        previous.sibling = node;
      }
      previous = node;
      bundle.chain.add(node);
      bundle.labels.put(i, "label " + random.nextInt(1_000_000));
      bundle.table[random.nextInt(bundle.table.length)] = node;
    }
    bundle.mixed.add(random.nextInt());
    bundle.mixed.add(random.nextDouble());
    bundle.mixed.add(new Object[] {previous, bundle.labels.get(0), null});
    bundle.mixed.add(new StringBuilder("unicode é ü ").append(index));
    bundle.ints = random.ints(8 + random.nextInt(64)).toArray();
    bundle.longs = random.longs(4 + random.nextInt(16)).toArray();
    bundle.chars = Long.toString(random.nextLong(), 36).toCharArray();
    bundle.doubles = random.doubles(random.nextInt(16)).toArray();
    bundle.bytes = new byte[64 + random.nextInt(512)];
    random.nextBytes(bundle.bytes);
    NODES_BY_NAME.put(previous.name, previous);
    RECENT.add(previous);
    if (RECENT.size() > 1000) {
      RECENT.removeFirst();
    }
    return bundle;
  }

  /** Starts daemon threads that each hold a local object, and waits until all of them hold it. */
  private static void startThreads() throws InterruptedException {
    CountDownLatch ready = new CountDownLatch(THREADS);
    CountDownLatch never = new CountDownLatch(1);
    for (int i = 0; i < THREADS; i++) {
      Bundle held = BUNDLES.isEmpty() ? new Bundle() : BUNDLES.get(i % BUNDLES.size());
      Thread thread = new Thread(() -> {
        Object[] local = {held, new int[128]};
        ready.countDown();
        try {
          never.await();
        } catch (InterruptedException e) {
          throw new IllegalStateException("interrupted while holding " + local.length, e);
        }
      }, "holder-" + i);
      thread.setDaemon(true);
      thread.start();
    }
    ready.await();
  }
}
