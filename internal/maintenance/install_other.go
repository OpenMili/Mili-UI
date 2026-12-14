//go:build !linux

package maintenance

func Register(_, _, _ string) error               { return ErrUnmanaged }
func Load(_, _ string) (*Installation, error)     { return nil, ErrUnmanaged }
func (*Installation) QueueUninstall(_ bool) error { return ErrUnmanaged }
func (*Installation) Uninstall(_ bool) error      { return ErrUnmanaged }
