// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package example.notes

interface NoteRepository {
    // False means the transaction failed and prior durable content is unchanged.
    fun commit(text: String): Boolean
}
