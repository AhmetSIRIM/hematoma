package com.example.notes;

import java.util.ArrayList;
import java.util.List;

/** Lives as long as the app, so a listener that is never removed lives as long too. */
final class SyncService {

  interface Listener {
    void onSynced(int noteCount);
  }

  static final SyncService INSTANCE = new SyncService();

  private final List<Listener> listeners = new ArrayList<>();

  void addListener(Listener listener) {
    listeners.add(listener);
  }
}
