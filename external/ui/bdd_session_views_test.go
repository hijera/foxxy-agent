//go:build http && ui

package ui

import (
	"testing"

	"github.com/cucumber/godog"
)

// The views of a chat are rendered components and the shell's routing, so
// each step runs the Vitest test that drives them: the header buttons, the
// tasks dock without a tab strip, the edits window, the plate over the composer,
// discarding from the edits, the Files window.
func TestWebUISessionViewsFeature(t *testing.T) {
	steps := []struct{ step, file, name string }{
		{`^the header shows files and background tasks as buttons in a row$`,
			"src/ui/chat/ChatHeader.test.tsx",
			"the header shows files and background tasks as buttons in a row"},
		{`^the workspace change count opens Edits by default$`, "src/ui/chat/ChatScreen.test.tsx", "the workspace change count opens Edits by default"},
		{`^the SVN workspace change count opens Edits by default$`, "src/ui/chat/ChatScreen.test.tsx", "the SVN workspace change count opens Edits by default"},
		{`^the VS Code chat hides the Files button$`, "src/ui/chat/ChatScreen.test.tsx", "the vscode chat hides the Files button"},
		{`^the IntelliJ chat hides the Files button$`, "src/ui/chat/ChatScreen.test.tsx", "the intellij chat hides the Files button"},
		{`^the changes card is shown when Git reports edits and Ctrl\+S toggles it$`,
			"src/ui/chat/ChatScreen.test.tsx",
			"the changes card is shown when Git reports edits and Ctrl+S toggles it"},
		{`^a button opens its view$`,
			"src/ui/chat/ChatHeader.test.tsx",
			"a button opens its view"},
		{`^the button of the view on show is pressed$`,
			"src/ui/chat/ChatHeader.test.tsx",
			"the button of the view on show is pressed"},
		{`^the edits open in their window, and the address names them$`,
			"src/ui/App.workspaceViews.test.tsx",
			"the edits open in their window, and the address names them"},
		{`^the background tasks open in the dock with no tab strip$`,
			"src/ui/App.workspaceViews.test.tsx",
			"the background tasks open in the dock with no tab strip"},
		{`^a running chat names its repository and reviews changes below the transcript$`,
			"src/ui/chat/ChatScreen.test.tsx",
			"a running chat names its repository and reviews changes below the transcript"},
		{`^a linked worktree is named in the tooltip of its branch$`,
			"src/ui/chat/WorkspaceBar.test.tsx",
			"a linked worktree: the repository's name, the branch glyph, and the worktree in the tooltip"},
		{`^before the chat starts the folder, branch and worktree are picks on the plate$`,
			"src/ui/chat/ChatScreen.test.tsx",
			"before the chat starts the folder, branch and worktree are picks on the plate"},
		{`^the start screen opens on the folder and the worktree choice remembered in this browser$`,
			"src/ui/App.workspaceHome.test.tsx",
			"the folder picked and the worktree checkbox are remembered in this browser"},
		{`^the start screen shows the branch the folder is on now$`,
			"src/ui/App.workspaceHome.test.tsx",
			"the start screen shows the branch the folder is on now"},
		{`^a desktop chat outside a repository keeps the folder picker$`,
			"src/ui/chat/ChatScreen.test.tsx",
			"a desktop chat outside a repository keeps the folder picker"},
		{`^a desktop folder choice opens a new chat without moving the previous session$`,
			"src/ui/App.workspaceHome.test.tsx",
			"a desktop folder choice opens a new chat without moving the previous session"},
		{`^the edits window is headed like the Files window$`,
			"src/ui/changes/EditsView.test.tsx",
			"is framed and headed like the Files window"},
		{`^the menu of the edits holds side by side, collapse all and discard all$`,
			"src/ui/changes/EditsView.test.tsx",
			"the menu holds side by side, collapse all and discard all"},
		{`^the tree of the edits lists only the changed files$`,
			"src/ui/changes/EditsView.test.tsx",
			"the tree lists only the changed files, in their folders"},
		{`^a file picked in the tree of the edits is scrolled to and marked$`,
			"src/ui/changes/EditsView.test.tsx",
			"a file picked in the tree is scrolled to and marked"},
		{`^a click beside the edits window puts it away$`,
			"src/ui/App.workspaceViews.test.tsx",
			"a click on the backdrop beside the edits window puts it away"},
		{`^discarding a file asks first, then puts it back through the server$`,
			"src/ui/changes/EditsView.test.tsx",
			"discarding a file asks first, then puts it back through the server"},
		{`^discarding everything asks first, and a refusal touches nothing$`,
			"src/ui/changes/EditsView.test.tsx",
			"discarding everything asks first, and a refusal touches nothing"},
		{`^the files open in a window over the chat, not in the dock$`,
			"src/ui/App.workspaceViews.test.tsx",
			"the files open in a window over the chat, not in the dock, and Escape closes it"},
		{`^the window shows the workspace tree beside an empty preview$`,
			"src/ui/files/FilesView.test.tsx",
			"the files window shows the workspace tree beside an empty preview"},
		{`^a file picked in the tree opens in a tab, and a second one beside it$`,
			"src/ui/files/FilesView.test.tsx",
			"a file picked in the tree opens in a tab, and a second one beside it"},
		{`^a file opens straight on its source, with no head over it$`,
			"src/ui/files/FilesView.test.tsx",
			"a file opens straight on its source, with no head over it"},
		{`^the filter searches the whole workspace$`,
			"src/ui/files/FilesView.test.tsx",
			"the filter searches the whole workspace, not only the folders opened"},
		{`^the names in the tree start where the filter's text does$`,
			"src/ui/files/filesWindowCss.test.ts",
			"a name in the tree starts where the filter's text does, its glyph where the magnifier is"},
		{`^a files address opens the window on its file$`,
			"src/ui/App.workspaceViews.test.tsx",
			"a files address opens the window on its file"},
		{`^Ctrl\+Shift\+F opens the files window and closes it$`,
			"src/ui/App.workspaceViews.test.tsx",
			"Ctrl+Shift+F opens the files window, and closes it"},
		{`^a saved classic preference opens the current layout$`, "src/ui/chat/Composer.test.tsx", "a saved classic preference opens the current layout"},
		{`^a card file opens just its diff in the drawer$`, "src/ui/changes/EditsView.test.tsx", "a card file opens just its diff in the drawer"},
		{`^an SVN working copy loads only the requested file preview$`, "src/ui/changes/EditsView.test.tsx", "an SVN working copy shows the same file and patch as a Git working copy"},
		{`^file names stay in Edits and Open in IDE requests the native diff in vscode$`, "src/ui/changes/EditsView.test.tsx", "file names stay in Edits and Open in IDE requests the native diff in vscode"},
		{`^file names stay in Edits and Open in IDE requests the native diff in intellij$`, "src/ui/changes/EditsView.test.tsx", "file names stay in Edits and Open in IDE requests the native diff in intellij"},
		{`^the file menu copies the path and Escape returns focus to the trigger$`, "src/ui/changes/EditsView.test.tsx", "the file menu copies the path and Escape returns focus to the trigger"},
		{`^Edits opens at its regular size unless Appearance opts into starting expanded$`, "src/ui/changes/EditsView.test.tsx", "Edits opens at its regular size unless Appearance opts into starting expanded"},
		{`^accept keeps the reviewed version and restores the buttons when the file changes$`, "src/ui/changes/EditsView.test.tsx", "accept keeps the reviewed version and restores the buttons when the file changes"},
	}
	suite := godog.TestSuite{
		Name: "web_ui_session_views",
		ScenarioInitializer: func(sc *godog.ScenarioContext) {
			for _, s := range steps {
				file, name := s.file, s.name
				sc.Step(s.step, func() error { return runVitestScenario(file, name) })
			}
		},
		Options: &godog.Options{
			Format:   "pretty",
			Paths:    []string{"../../features/web_ui_session_views.feature"},
			TestingT: t,
			Strict:   true,
		},
	}
	if suite.Run() != 0 {
		t.Fatal("web UI session views feature failed")
	}
}
