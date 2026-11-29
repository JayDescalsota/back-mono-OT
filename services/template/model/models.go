package model

type FormTemplate struct {
	ID        string `json:"id"`
	BranchID  string `json:"branchId"`
	Title     string `json:"title"`
	Type      string `json:"type"`
	Status    string `json:"status"`
	Version   int    `json:"version"`
	Schema    string `json:"schema"`
	UpdatedAt string `json:"updatedAt"`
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
