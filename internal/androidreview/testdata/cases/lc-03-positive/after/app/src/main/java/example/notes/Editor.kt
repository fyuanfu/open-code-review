// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package example.notes

class Editor(private val bus: SyncBus) {
    private val listener: () -> Unit = { refresh() }
    var refreshes = 0
    private fun refresh() { refreshes++ }
    fun onStart() { bus.add(listener); refresh() }
    fun onStop() { bus.remove { refresh() } }
}
