package core

// PresetOpener builds the Trigger screen for one job with the named preset
// already chosen (the summary opens with its values; the builds go to the
// Selection Run Monitor). Screens take it as a constructor dependency, so none
// imports the Trigger.
type PresetOpener func(job, preset string) Screen
