# Changelog

## [3.1.0] - 2026-12-28

### Changed
- Publish the project under the MIT license
- Rewrite the README, with installation steps for the ready binaries
- Use the Makefile on every system and remove `build.bat`. On Windows, a build needs GNU Make and Git Bash

### Fixed
- Query the new official page at `internet.siberguvenlik.gov.tr`. The old BTK address no longer exists, so version 3.0.9 and older versions cannot query any site
- Retry a query in the TUI after a CAPTCHA failure, up to 3 attempts as in the CLI

## [3.0.9] - 2026-12-28

### Fixed
- Stop an invalid byte in an answer from repeating history entries at each save

## [3.0.8] - 2026-12-28

### Changed
- Use `gemini-3.5-flash-lite` as the default model
- Build with Go 1.26.12, which has the current security fixes of the standard library

### Fixed
- Fit long errors and the result screen to the size of the terminal
- Show a progress text that is correct for every step of a query
- Keep the table cursor on a row after the history changes
- Keep the history entries that another instance saved in the same directory
- Remove control characters from a loaded history
- Save the history to the target of a symbolic link and keep its file mode

## [3.0.7] - 2026-12-28

### Changed
- Take only `GEMINI_API_KEY`, `GEMINI_MODEL` and `USER_AGENT` from `.env`. Set a proxy in the system environment
- Stop a list after a Gemini quota or API key error and report the remaining domains as not queried
- Return exit code 1 when every query fails
- Print the reason and the number of each new attempt

### Fixed
- Report each invalid domain as a failed result in JSON output
- Accept options after a domain, and report a wrong option in Turkish and in JSON mode
- Reject a BTK text with an unknown meaning instead of reporting the site as accessible
- Read BTK texts with HTML entities, tags and line breaks correctly, so that no decision details are lost
- Accept domains with a punycode top-level domain, such as `.xn--p1ai`
- Keep a history file that cannot be loaded instead of overwriting it
- Show the result when the history cannot be saved, and clear the error of an earlier input
- Ignore a byte order mark at the start of `.env` and of a list file
- Report a `.env` file that cannot be opened
- Remove the space around environment values and reject control characters in them
- Name an invalid Gemini API key in the error
- Retry a broken CAPTCHA download, but not after a rate limit answer of BTK
- Reject a CAPTCHA answer that is not an image
- Escape control characters of a skipped domain in the output

## [3.0.6] - 2026-12-28

### Changed
- Remove the emojis from the README

## [3.0.5] - 2026-12-28

### Changed
- Name the key that quits on the TUI input screen

### Fixed
- Stop a lone quote in `.env` from crashing the program
- Write the query history atomically
- Let Ctrl+C quit during a query
- Stop progress lines from printing over the TUI screen
- Show the full status text and the full court name in the history table
- Give the input its focus back after clearing the history
- Keep percent signs in query error messages

## [3.0.4] - 2026-09-17

### Changed
- Delete old build artifacts of the repository on a schedule. The program has no change

## [3.0.3] - 2026-03-21

### Changed
- Update the build commands, the Go version, the TUI shortcuts and the file list in the README

## [3.0.2] - 2026-03-21

### Changed
- Add Makefile and GoReleaser config, adapt build.bat for project
- Remove build.sh script in favor of Makefile
- Remove dead gzip handling in getCaptcha
- Drain response body in getSessionCookies for connection reuse

### Fixed
- Only allow q-quit in non-input TUI states (domains with "q" were untypeable)
- Display correct result after refreshing non-last history entry
- Detect unexpected BTK response format instead of false positive "accessible"
- Check scanner error after loading .env file
- Clear error on Esc from result state
- Reset refreshingIdx on query error
- Use errors.New in retry error wrapping to prevent format string issues
- Set timestamp on query results for history tracking
- Handle saveHistory errors and display to user
