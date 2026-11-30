package model

type FormTemplate struct {
	ID                string  `json:"id"`
	BranchID          string  `json:"branchId"`
	Title             string  `json:"title"`
	Type              string  `json:"type"`
	AppointmentTypeID *string `json:"appointmentTypeId,omitempty"`
	DisciplineID      *string `json:"disciplineId,omitempty"`
	Status            string  `json:"status"`
	Version           int     `json:"version"`
	VersionID         string  `json:"versionId"`
	Schema            string  `json:"schema"`
	UpdatedAt         string  `json:"updatedAt"`
}

type FormSubmission struct {
	ID                string  `json:"id"`
	TemplateID        string  `json:"templateId"`
	TemplateVersionID string  `json:"templateVersionId"`
	Values            string  `json:"values"`
	ContextType       *string `json:"contextType,omitempty"`
	ContextID         *string `json:"contextId,omitempty"`
	CreatedAt         string  `json:"createdAt"`
}

// FormSubmissionView is a saved submission with its own copy of the form it
// answered, so other screens can render it without extra lookups.
type FormSubmissionView struct {
	ID                string `json:"id"`
	TemplateID        string `json:"templateId"`
	TemplateTitle     string `json:"templateTitle"`
	TemplateVersion   int    `json:"templateVersion"`
	TemplateVersionID string `json:"templateVersionId"`
	Schema            string `json:"schema"`
	Values            string `json:"values"`
	CreatedAt         string `json:"createdAt"`
}

// FormSubmissionUpgrade reports whether saved answers could be carried to the
// newest published template version, or which answers the user still needs.
type FormSubmissionUpgrade struct {
	Status      string              `json:"status"`
	Message     *string             `json:"message,omitempty"`
	Submission  *FormSubmissionView `json:"submission,omitempty"`
	Version     int                 `json:"version"`
	Schema      string              `json:"schema"`
	Values      string              `json:"values"`
	MissingKeys []string            `json:"missingKeys"`
	RemovedKeys []string            `json:"removedKeys"`
}
