package pack

func anchorRegistryOf(opts *Options) *AnchorRegistry {
	if opts == nil || opts.AnchorRegistry == nil {
		return nil
	}
	return opts.AnchorRegistry.(*AnchorRegistry)
}

func anchorPluginOf(opts *Options) *fyamlAnchors {
	if opts == nil || opts.AnchorPlugin == nil {
		return nil
	}
	return opts.AnchorPlugin.(*fyamlAnchors)
}

func anchorHintOf(opts *Options) *AnchorHintPolicy {
	if opts == nil || opts.AnchorHint == nil {
		return nil
	}
	return opts.AnchorHint.(*AnchorHintPolicy)
}
