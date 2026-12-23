package sandboxpolicy

import "fmt"

func appendPrivateEntries(entries []Entry, req Request) ([]Entry, error) {
	if req.ProcessOutputRoot != "" {
		output, err := processOutputEntry(req.ProcessOutputRoot)
		if err != nil {
			return nil, err
		}

		entries = append(entries, output)
	}

	for _, path := range req.Masked {
		mask, err := resolveRule(Rule{Deny: path})
		if err != nil {
			return nil, fmt.Errorf("masked path: %w", err)
		}

		entries = append(entries, mask)
	}

	grants, err := resolveRuleGroup("box grants", req.BoxGrants)
	if err != nil {
		return nil, err
	}

	return append(entries, grants...), nil
}
