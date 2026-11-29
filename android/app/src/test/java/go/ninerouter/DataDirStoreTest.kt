package go.ninerouter.app

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config

/**
 * Pins the two behaviours that decide whether an operator can use one location.
 *
 * Both were missing rather than broken: there was no way to de-select a saved
 * folder, and picking a folder twice made two rows for one database. The tests
 * exist because both are easy to reintroduce - a `setActive`-only API feels
 * complete until an operator asks how to go back to the app's own storage.
 */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [34])
class DataDirStoreTest {

    private fun store() = DataDirStore(RuntimeEnvironment.getApplication())

    @Test
    fun `clearing active leaves no entry active`() {
        val store = store()
        store.add(label = "first", path = "/tmp/one", isContentUri = false)
        store.add(label = "second", path = "/tmp/two", isContentUri = false)

        store.clearActive()

        assertTrue(
            "expected no entry to hold the active mark",
            store.entries().none { it.active },
        )
    }

    @Test
    fun `clearing active keeps the entries so they can be switched back to`() {
        val store = store()
        store.add(label = "keep", path = "/tmp/keep", isContentUri = false)

        store.clearActive()

        // The rows must survive: "use the default for now" is not "forget where
        // my data is", and re-picking a folder the app already holds a grant for
        // would be a round trip through the system picker.
        assertEquals(1, store.entries().size)
    }

    @Test
    fun `the default resolves again once active is cleared`() {
        val store = store()
        val added = store.add(label = "picked", path = "/tmp/picked", isContentUri = false)
        assertTrue("a fresh entry is the active one", added.active)

        store.clearActive()

        assertEquals(null, store.active())
    }

    @Test
    fun `adding the same path twice does not make two rows`() {
        val store = store()
        store.add(label = "Documents", path = "/tmp/documents", isContentUri = false)

        val again = store.add(label = "Documents", path = "/tmp/documents", isContentUri = false)

        assertEquals(1, store.entries().size)
        // The existing entry comes back rather than a new one, so the row the
        // operator already sees stays the only row.
        assertEquals(store.entries().first().id, again.id)
    }

    @Test
    fun `adding the same path twice leaves it active`() {
        val store = store()
        store.add(label = "picked", path = "/tmp/picked", isContentUri = false)
        store.clearActive()

        val again = store.add(label = "picked", path = "/tmp/picked", isContentUri = false)

        // A re-pick is an operator saying "use this one", which has to win even
        // when the entry already existed and had been de-selected.
        assertTrue(again.active)
        assertTrue(store.entries().single { it.id == again.id }.active)
    }

    @Test
    fun `different paths stay distinct`() {
        val store = store()
        store.add(label = "one", path = "/tmp/one", isContentUri = false)
        store.add(label = "two", path = "/tmp/two", isContentUri = false)

        assertEquals(2, store.entries().size)
    }

    @Test
    fun `removing the active entry leaves another active rather than none`() {
        val store = store()
        val first = store.add(label = "first", path = "/tmp/one", isContentUri = false)
        val second = store.add(label = "second", path = "/tmp/two", isContentUri = false)

        store.remove(second.id)

        // Falling back to no active would silently return the gateway to the
        // app-private folder, which is not the folder the operator chose.
        assertFalse(store.entries().any { it.id == second.id })
        assertTrue("the remaining entry takes over", store.entries().single().active)
        assertEquals(first.id, store.active()?.id)
    }

    @Test
    fun `removing the last entry leaves nothing active`() {
        val store = store()
        val only = store.add(label = "only", path = "/tmp/only", isContentUri = false)

        store.remove(only.id)

        assertTrue(store.entries().isEmpty())
        assertEquals(null, store.active())
    }
}