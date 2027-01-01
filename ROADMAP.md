# Nordo Roadmap

<!--
Use this document to structure Roadmap items for current and
furture builds of Nordo. Whether you are an agent or a human
being, this should be your roadmap guide and scratchpad for
everything future prep. We will plan to move roadmap items
with their updates on Linear when there is a solid build for
Nordo.-->

This file contains all of the planned features and roadmap items for Nordo. To
check what has already changed, refer to the [CHANGELOG.md](CHANGELOG.md). Note
that the roadmap will change as we begin to iterate on what exists, what will
exist and whats planned for the release candidate.

## Next: v1.0.0-beta.2

v1.0.0-beta.2 is planned to allow Nordo to grow from editing a single file to
working on a whole project.

- [x] **Themes:** your own themes in Lua or JSON, a theme picker, and a config that applies when you save it.
- [ ] **Tabs:** work with several files at once and switch between them.
- [ ] **Outside changes:** notice when another program changes an open file, not only when you save it.
- [ ] **Fuzzy finder:** type part of a name to find files, open tabs and commands.
- [ ] **Tree view:** a sidebar with the project's folders and files, which opens files in tabs.
- [ ] **Project search:** find text in every file of the project, and jump to it.
- [ ] **Reopen tabs:** bring back a project's tabs when you return to it.

## Later Features (Unplanned)

This section contains a list of features that might be something to add in
later patches or builds of Nordo. These should be ideas that arent that
concrete but are still interesting to build ontop of a version when there
is time or room for the feature.

- **Splits:** be able to see two files, or two parts of one, side by side or bottom top layout.
- **Git marks:** show what has changed since the last commit.
    - Add a popup when autofetching changes from a git repo to Nordo?
- **Language servers (LSP):** completion, errors and go to definition.
    - This is harder since we have to provide support for a variety of languages.

<!--TODO(gui): - **GUI editor:** the same editor in its own window.-->

## Released

### v1.0.0-beta.1

- [x] Build the editing core: text, undo and redo, selection and search.
- [x] Add the Lua config, hooks, macros and plugins.
- [x] Build the terminal editor.
- [x] Add syntax highlighting.
- [x] Package Nordo for macOS, Linux and Windows.
