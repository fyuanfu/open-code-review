// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package example.notes

class Editor(private val repo: NoteRepository) {
    var saved = false
    fun save(text: String) {
        saved = true
        repo.commit(text.trim())
    }
}
