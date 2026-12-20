// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package example.notes

class SyncBus {
    private val callbacks = mutableListOf<() -> Unit>()
    fun add(callback: () -> Unit) { callbacks.add(callback) }
    fun remove(callback: () -> Unit) { callbacks.remove(callback) }
    fun emit() { callbacks.toList().forEach { it() } }
}
