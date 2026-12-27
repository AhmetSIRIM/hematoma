package android.os;

/**
 * Stands in for Android's class. Shark and hematoma take a heap dump for an Android one only when
 * it has these fields.
 */
public class Build {

  // Not compile time constants, so that using them loads the class into the heap.
  public static final String MANUFACTURER = String.valueOf("Example");
  public static final String ID = String.valueOf("EXAMPLE.1");

  public static class VERSION {
    public static final int SDK_INT = Integer.parseInt("34");
  }
}
