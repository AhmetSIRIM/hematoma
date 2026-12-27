package android.app;

/** Stands in for Android's class, with the one field that says whether an activity is leaking. */
public class Activity {

  private boolean mDestroyed;

  public void destroy() {
    mDestroyed = true;
  }
}
