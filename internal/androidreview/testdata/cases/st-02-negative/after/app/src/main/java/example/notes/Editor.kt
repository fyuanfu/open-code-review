// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package example.notes

import java.io.IOException
interface Repository { fun read(): String }
class Editor(private val repo: Repository) {
    var loading = false
    var error = false
    var text = ""
    fun refresh() {
        loading = true
        error = false
        try { text = repo.read() } catch (e: IOException) { error = true; return }
        finally { loading = false }
    }
}
