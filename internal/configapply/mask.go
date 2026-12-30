package configapply

// Mask uses the same current-document values and masking as config_edit refusals.
func (a *Service) Mask(text string) string {
	document, _ := a.ops.ReadDocument()
	_, values := a.hide(string(document))

	return a.maskRefusal(text, values, false)
}
