// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package example.notes

class Editor(private val export: ExportService, private val store: ExportStore, private val screen: ExportScreen) {
    fun start(id: String) { export.run(id) { store.markDone(id) } }
}
