// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package example.notes

import java.io.IOException
interface NoteRepository { fun save(text: String) }
class Editor(private val repo: NoteRepository) {
    var text = ""
    var error = false
    fun save() {
        error = false
        try { repo.save(text) } catch (e: IOException) { error = true }
        finally { text = "" }
    }
}
