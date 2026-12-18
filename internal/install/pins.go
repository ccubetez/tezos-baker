package install

// Octez 26.0. Linux — gitlab.com/api/v4/projects/3836952/packages/78538468/package_files.
// macOS — github.com/drchrispinnock/homebrew-octez/releases/tag/octez-v26.0.
// Сверять вне приложения при обновлении вместе с ключом и двумя подписями.
type pin struct {
	size     int64
	sha, sig string
}

var binaries = map[string]map[string]pin{
	"linux/amd64": {
		"octez-node":     {109961952, "5b9d3ca8f1e7fc899e2d16a9e70be53bb24382c763d3ade30a3ce73ba2f53cfa", "659a40281f432e8d4b4ae7ce0918c0f1778d69ea8a7eb21c40913f00ae2f113d"},
		"octez-dal-node": {62511388, "f433aa650a41728aa1ca30f725d9e03fa379383de9e4e3e2bb2cfd8c36483be9", "c560268e8c2e9ea707e8a97d2cf8621bb553368978bcd637f29aaceb38544667"},
		"octez-client":   {107019060, "508a2c7dfa12ab6f09e790ee8e8130909e9780bd402f944f59de34b6f9a27b38", "db8c91214053dab7c8f1979fbe518baed90f685c5fcfea61ecfed16ae2647a4f"},
		"octez-baker":    {76181932, "cb5868221bc8e138ed414de48cbefd2f44e45dcfc4de70e01941a2ba3416ea94", "88458c05fede483187158c71964db41333060328fc927487a0e46ac77a6d84ec"},
		"octez-accuser":  {58277548, "0661da263f381959b10ddc96e3a5f6ca78751d435ed0008897df0f1d88d65075", "6392864a7d79385ff9b38f2e9abcc5d9dd42733ba4d4e0294d64c9ad05f25ea1"},
		"octez-signer":   {35622140, "116455bddf9d17c84bd16c72a1bfe1285d913f06ba11019c74510197be66a81c", "67afee4b4f17a653d1637f50f07bfba6b7c9414256f14255990e0a8a61422c29"},
	},
	"linux/arm64": {
		"octez-node":     {123765656, "e2619e8a023e178d57aa9b0261716a48d18886dd6559987f68e297ced5da066d", "6a14dbc47b6901c62e5b6e3db318c7a1080c49baca1b4b58d84498c25e558fb6"},
		"octez-dal-node": {129173032, "522fc0e4a855a2f25987f23fe65dbd3d199426ef5db424e5aa1cbda3a428ba10", "0cb670b61de92620b89dd028a6e3408dd888f57a1eeb1d8bec53e09b69faed84"},
		"octez-client":   {194063712, "243e69db78fdb1896d557d9595315fa6f1d19deaffe461698bf8d1d4b5926d07", "9138d31aa1fc1bd35db82e5777dbccb84cd35a63f3bfc2b4232a528aeebd55d8"},
		"octez-baker":    {151103108, "00d66c897e008ec6173d87d0ac6ae70ee28bb576a57a543b337a8d1419c9d4d0", "4b2177d45a2badba2d17fb5d128e9bd52a3fe3a2771d3b2eb9b0d47fb6e5e6ac"},
		"octez-accuser":  {92970804, "8c61d6e708fdcf1c7ee24e1e22caf2e16632c15cf87f555078508dba16e21434", "6309f4862a1ae38eef6d769c53890235f5fa142892b609b1b8a3eba452010a90"},
		"octez-signer":   {37554540, "e71865a5484c0341ec75f67aa795debf6de828eadd74217519aa79b424da2980", "c20d0c9abfdfecc8e62027cee74e8c823386b0d8c8596fa549739a7a75cd0a1d"},
	},
	"darwin/amd64": {
		"octez-node":     {96113733, "69177706571b2b0b893b19f43fa038600b321115af71f002ced719af5d939003", ""},
		"octez-dal-node": {52082835, "75d66d6744dd7719dd315494a589ebccd3cee672389de22915ab76dc7c85e0e6", ""},
		"octez-client":   {263492067, "453d68fb2c2bf72eaf76eed8df9d66434124fe830002d982c503deed1b3cf293", ""},
		"octez-baker":    {111257786, "d3d60f6556f3d5bf28bdb7ff0ff0c38a1fefdaad1f06c6ac7927d09f1e49f1c6", ""},
		"octez-signer":   {19372841, "ac36b878453c99ca89ce966975c9a80f211df1d8aee1846b692531ffe348bb20", ""},
	},
	"darwin/arm64": {
		"octez-node":     {102338486, "384444e9c8a3dca68bb8780f7e2d54b80856eed0157706416851b02f042c59b2", ""},
		"octez-dal-node": {55282990, "c3c1c9a9b2bfd85bca3d7510885fc37f8628bddebe250207a43a8d912a0e5cbc", ""},
		"octez-client":   {286068644, "a65833add161e0c3d6494d23555dd57418cfd44cee5b26732db443525af9ae7e", ""},
		"octez-baker":    {118048895, "9ae43f30d31273fe2ca3aa39432003a9fdcfadaece05bb68873202c5b318bd3c", ""},
		"octez-signer":   {20216226, "c70d17bdcb4a67c3501675770e154c745c37cfc27aaf4ce342c0c3181ebbf1ae", ""},
	},
}
