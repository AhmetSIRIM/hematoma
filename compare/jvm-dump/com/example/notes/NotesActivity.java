package com.example.notes;

import android.app.Activity;
import android.os.Build;

/** A screen that registers a listener and, as the leak, never removes it. */
final class NotesActivity extends Activity {

  private final String device = Build.MANUFACTURER + " " + Build.ID + " " + Build.VERSION.SDK_INT;

  private String status = "";

  void create() {
    SyncService.INSTANCE.addListener(new SyncService.Listener() {
      @Override
      public void onSynced(int noteCount) {
        status = noteCount + " notes on " + device;
      }
    });
  }
}
