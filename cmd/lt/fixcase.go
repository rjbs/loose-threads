package main

import (
	"fmt"

	"github.com/rjbs/loosethreads/internal/project"
	"github.com/rjbs/loosethreads/internal/store"
)

func init() {
	register(&command{"fix-case", "rename projects whose ids differ from this one's only in letter case", runFixCase})
}

// runFixCase handles a repository renamed to change only the case of its
// name: project ids match exactly, so the threads recorded under the old
// spelling are stranded until their project is given the new one.
func runFixCase(args []string) error {
	fs := newFlagSet("fix-case", "")
	projectID := fs.String("project", "", "project id (default: derived from the working directory)")
	really := fs.Bool("really", false, "make the change, rather than only reporting it")
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 0 {
		fs.Usage()
		return fmt.Errorf("fix-case takes no arguments")
	}

	id := *projectID
	if id == "" {
		ident, err := project.Identify(".")
		if err != nil {
			return err
		}
		id = ident.ID
	}

	s, err := store.Open("")
	if err != nil {
		return err
	}
	defer s.Close()
	changes, err := s.FixCase(id, !*really)
	if err != nil {
		return err
	}
	for _, c := range changes {
		fmt.Printf("%s -> %s (%d threads)\n", c.From, id, c.Threads)
	}
	switch {
	case len(changes) == 0:
		fmt.Printf("no project differs from %s only in case; nothing to do\n", id)
	case !*really:
		fmt.Println("dry run: nothing changed; run again with --really to rename")
	default:
		syncAllInBackground(s)
	}
	return nil
}
