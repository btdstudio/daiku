//! Tracks the DEC private modes a repaint must restore.
//!
//! The reader feeds every chunk of output through [`ModeTracker::feed`].
//! After a reset and replay, [`ModeTracker::restore`] sets the modes again.
//! State is kept across calls, so a sequence split between two reads is seen.

/// The tracked modes, in the order `restore` emits them. Alternate screen first.
/// Mode 25 is last: for it, "on" in the tracker means the cursor is hidden.
const TRACKED: [u16; 14] = [
    47, 1047, 1049, 9, 1000, 1002, 1003, 1005, 1006, 1015, 1004, 2004, 1, 25,
];
const CURSOR: u16 = 25;

/// Modes that are one setting each: setting a member clears the others.
const GROUPS: [&[u16]; 3] = [
    &[9, 1000, 1002, 1003],
    &[1005, 1006, 1015],
    &[47, 1047, 1049],
];

/// The longest parameter list kept. A longer one is dropped.
const PARAM_CAP: usize = 32;

#[derive(Debug, Clone, Copy, PartialEq, Eq, Default)]
enum State {
    #[default]
    Ground,
    Esc,
    Csi,
    CsiPrivate,
}

#[derive(Debug, Clone, Default)]
pub struct ModeTracker {
    state: State,
    params: Vec<u8>,
    /// The parameter list passed `PARAM_CAP`: ignore the sequence.
    too_long: bool,
    on: [bool; TRACKED.len()],
}

impl ModeTracker {
    pub fn feed(&mut self, bytes: &[u8]) {
        for &b in bytes {
            self.step(b);
        }
    }

    fn step(&mut self, b: u8) {
        match self.state {
            State::Ground => {
                if b == 0x1b {
                    self.state = State::Esc;
                }
            }
            State::Esc => match b {
                b'[' => self.state = State::Csi,
                b'c' => {
                    self.on = [false; TRACKED.len()];
                    self.state = State::Ground;
                }
                0x1b => {}
                _ => self.state = State::Ground,
            },
            State::Csi => match b {
                b'?' => {
                    self.params.clear();
                    self.too_long = false;
                    self.state = State::CsiPrivate;
                }
                0x1b => self.state = State::Esc,
                _ => self.state = State::Ground,
            },
            State::CsiPrivate => match b {
                b'0'..=b'9' | b';' => {
                    if self.params.len() < PARAM_CAP {
                        self.params.push(b);
                    } else {
                        self.too_long = true;
                    }
                }
                b'h' | b'l' => {
                    if !self.too_long {
                        self.apply(b == b'h');
                    }
                    self.params.clear();
                    self.too_long = false;
                    self.state = State::Ground;
                }
                0x1b => {
                    self.params.clear();
                    self.too_long = false;
                    self.state = State::Esc;
                }
                _ => {
                    self.params.clear();
                    self.too_long = false;
                    self.state = State::Ground;
                }
            },
        }
    }

    fn apply(&mut self, set: bool) {
        for part in self.params.split(|&c| c == b';') {
            let Some(n) = parse(part) else { continue };
            if let Some(i) = TRACKED.iter().position(|&m| m == n) {
                // For the cursor, "on" means hidden.
                self.on[i] = if n == CURSOR { !set } else { set };
                if set && let Some(group) = GROUPS.iter().find(|g| g.contains(&n)) {
                    for (j, m) in TRACKED.iter().enumerate() {
                        if *m != n && group.contains(m) {
                            self.on[j] = false;
                        }
                    }
                }
            }
        }
    }

    /// The bytes that set the tracked modes again after a reset.
    pub fn restore(&self) -> Vec<u8> {
        let mut out = Vec::new();
        for (i, &mode) in TRACKED.iter().enumerate() {
            if !self.on[i] {
                continue;
            }
            let end = if mode == CURSOR { 'l' } else { 'h' };
            out.extend_from_slice(format!("\x1b[?{mode}{end}").as_bytes());
        }
        out
    }
}

/// A decimal parameter, or `None` when empty or too large.
fn parse(part: &[u8]) -> Option<u16> {
    if part.is_empty() {
        return None;
    }
    let mut n: u32 = 0;
    for &c in part {
        n = n * 10 + u32::from(c - b'0');
        if n > u32::from(u16::MAX) {
            return None;
        }
    }
    Some(n as u16)
}

#[cfg(test)]
mod tests {
    use super::*;

    fn fed(s: &[u8]) -> ModeTracker {
        let mut t = ModeTracker::default();
        t.feed(s);
        t
    }

    #[test]
    fn each_tracked_mode_sets_and_clears() {
        for &mode in &TRACKED {
            if mode == CURSOR {
                continue;
            }
            let mut t = ModeTracker::default();
            t.feed(format!("\x1b[?{mode}h").as_bytes());
            assert_eq!(t.restore(), format!("\x1b[?{mode}h").into_bytes(), "{mode}");
            t.feed(format!("\x1b[?{mode}l").as_bytes());
            assert!(t.restore().is_empty(), "{mode}");
        }
    }

    #[test]
    fn a_hidden_cursor_restores_and_a_visible_one_does_not() {
        let mut t = fed(b"\x1b[?25l");
        assert_eq!(t.restore(), b"\x1b[?25l");
        t.feed(b"\x1b[?25h");
        assert!(t.restore().is_empty());
        assert!(ModeTracker::default().restore().is_empty());
    }

    #[test]
    fn a_multi_parameter_sequence_sets_each_tracked_mode() {
        let t = fed(b"\x1b[?1049;2004;7;1006h");
        assert_eq!(t.restore(), b"\x1b[?1049h\x1b[?1006h\x1b[?2004h");
        let mut t = t;
        t.feed(b"\x1b[?2004;1049l");
        assert_eq!(t.restore(), b"\x1b[?1006h");
    }

    #[test]
    fn untracked_modes_and_other_sequences_are_ignored() {
        let t = fed(b"\x1b[?7h\x1b[?12l\x1b[1;2H\x1b[31m\x1b[2J text \x1b[h");
        assert!(t.restore().is_empty());
    }

    #[test]
    fn setting_one_member_of_a_group_clears_the_others() {
        let mut t = fed(b"\x1b[?1002h\x1b[?1000h");
        assert_eq!(t.restore(), b"\x1b[?1000h");
        t.feed(b"\x1b[?1000l");
        assert!(t.restore().is_empty());
        assert_eq!(fed(b"\x1b[?1006h\x1b[?1015h").restore(), b"\x1b[?1015h");
        assert_eq!(fed(b"\x1b[?1049h\x1b[?47h").restore(), b"\x1b[?47h");
        // Clearing one member leaves the others alone.
        assert_eq!(
            fed(b"\x1b[?1002h\x1b[?1006h\x1b[?1000l").restore(),
            b"\x1b[?1002h\x1b[?1006h"
        );
    }

    #[test]
    fn ris_clears_everything() {
        let mut t = fed(b"\x1b[?1049h\x1b[?25l\x1b[?2004h");
        assert!(!t.restore().is_empty());
        t.feed(b"\x1bc");
        assert!(t.restore().is_empty());
    }

    #[test]
    fn a_sequence_split_anywhere_gives_the_same_result() {
        let seq = b"\x1b[?1049;2004h";
        let whole = fed(seq).restore();
        assert_eq!(whole, b"\x1b[?1049h\x1b[?2004h");
        for at in 0..=seq.len() {
            let mut t = ModeTracker::default();
            t.feed(&seq[..at]);
            t.feed(&seq[at..]);
            assert_eq!(t.restore(), whole, "split at {at}");
        }
    }

    #[test]
    fn an_overlong_parameter_list_is_dropped_and_the_tracker_recovers() {
        let mut seq = b"\x1b[?1049".to_vec();
        for _ in 0..40 {
            seq.extend_from_slice(b";7");
        }
        seq.push(b'h');
        let mut t = fed(&seq);
        assert!(t.restore().is_empty());
        assert!(t.params.len() <= PARAM_CAP);
        t.feed(b"\x1b[?2004h");
        assert_eq!(t.restore(), b"\x1b[?2004h");
    }

    #[test]
    fn restore_order_is_fixed_with_the_alternate_screen_first() {
        let t = fed(b"\x1b[?25l\x1b[?1h\x1b[?2004h\x1b[?1004h\x1b[?1006h\x1b[?1000h\x1b[?1049h");
        assert_eq!(
            t.restore(),
            b"\x1b[?1049h\x1b[?1000h\x1b[?1006h\x1b[?1004h\x1b[?2004h\x1b[?1h\x1b[?25l"
        );
    }
}
