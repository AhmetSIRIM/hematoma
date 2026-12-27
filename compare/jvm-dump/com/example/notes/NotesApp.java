package com.example.notes;

import com.sun.management.HotSpotDiagnosticMXBean;
import java.io.IOException;
import java.lang.management.ManagementFactory;

/** Fills its heap, leaks one destroyed activity, and dumps the JVM it runs in to an hprof file. */
public final class NotesApp {

  public static void main(String[] args) throws IOException, InterruptedException {
    NoteLibrary.fill(Integer.parseInt(args[0]));
    openAndCloseScreen();
    ManagementFactory.getPlatformMXBean(HotSpotDiagnosticMXBean.class).dumpHeap(args[1], true);
  }

  /** A method of its own, so that no local variable of main holds the activity. */
  private static void openAndCloseScreen() {
    NotesActivity activity = new NotesActivity();
    activity.create();
    activity.destroy();
  }
}
