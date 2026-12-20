// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package example.notes

interface ExportService {
    // Application-owned work; completion is delivered even after screen destruction.
    fun run(id: String, done: () -> Unit)
}
interface ExportStore {
    fun markStarted(id: String)
    fun markDone(id: String)
}
interface ExportScreen {
    // Only callable while its owning view is attached.
    fun showDone(id: String)
}
