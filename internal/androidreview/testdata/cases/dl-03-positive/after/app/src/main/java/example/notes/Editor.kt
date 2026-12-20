// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package example.notes

class Editor(private val files: AttachmentStore) {
    fun replace(data: ByteArray) {
        files.deleteOriginal()
        val staged = files.stage(data)
        files.replaceAtomically(staged)
    }
}
