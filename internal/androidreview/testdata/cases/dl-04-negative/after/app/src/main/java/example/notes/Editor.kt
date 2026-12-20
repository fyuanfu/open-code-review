// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package example.notes

class Editor(private val store: VersionedStore) {
    fun autosave(id: String, version: Long, text: String) {
        store.compareAndSet(id, version, text.trimEnd())
    }
}
