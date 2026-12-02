package dev.linker.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class OnboardingTest {
    @Test
    fun shows() {
        // Never seen, no lines: shown.
        assertTrue(Onboarding.shows("", 0))
        // Never seen, but lines already: not unasked; nor before the status is known.
        assertFalse(Onboarding.shows("", 3))
        assertFalse(Onboarding.shows("", null))
        // Reopened from Settings: shown whatever the lines.
        assertTrue(Onboarding.shows("active", 3))
        assertFalse(Onboarding.shows("done", 0))
        assertFalse(Onboarding.shows("skipped", 0))
    }

    @Test
    fun steps() {
        assertEquals(1, Onboarding.step(0, false))
        assertEquals(2, Onboarding.step(4, false))
        assertEquals(3, Onboarding.step(4, true))
    }
}
