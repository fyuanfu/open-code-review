// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package example.notes

interface DraftStore {
    // Durable backing store shared by recreated processes.
    fun read(): String
    // Returns only after durable commit; throws on failure.
    fun write(value: String)
}
