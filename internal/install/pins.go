package install

// Octez 26.1. Linux — gitlab.com/api/v4/projects/3836952/packages/81268428/package_files.
// macOS — github.com/drchrispinnock/homebrew-octez/releases/tag/octez-v26.1.
// Сверять вне приложения при обновлении вместе с ключом и двумя подписями.
type pin struct {
	size     int64
	sha, sig string
}

var binaries = map[string]map[string]pin{
	"linux/amd64": {
		"octez-node":     {109975480, "9cab62463ae94e86cd4afdb79181b5ff15cfb25036cbc6f0aac0dbc7b86ce23a", "94bf33172517676929982188afe9c03321d525f2e4a8da4c6df2e1446923db9c"},
		"octez-dal-node": {62525232, "815b8d196dfc28db12a116c65eb5cb09afec114daab87154dd85e1975f9af0e9", "8df927f0e442a106795bb7ed601ceb2dc6bb3097e534fd7583841bf46826413f"},
		"octez-client":   {107032528, "8fd14fa883010f28a1d27c6a5405a9c155e44b1cce60169ab4904aa5e5e3e902", "483a7a50b7006417d5e0196c3903c361c9a1b883f322667922945f903d0337c1"},
		"octez-baker":    {76196832, "f7e068334efc73596031f9dfe2df9e95ffa04f767a574585654d65c4c6763a80", "fd1eba0b5330afba33f80f17e4b4d98bd38badb0ea148df7bc2bea376b3b2b06"},
		"octez-accuser":  {58290548, "59fce395cc5cda30d2cb2b8b77652c2326bff664a3d6ce24deac80a938ed7274", "bc42a7d32b6806884a3e4da6474dcd40fa7c7d1b72c9710cab546be5d344988e"},
		"octez-signer":   {35629660, "243a4421dad1998e38c573b7f48318d091da6c67befc285a1f1a064cad168ace", "bfd85d60e4e40d279b58c1458316d7c47aeb40f795666242ba43eb46fe1b4861"},
	},
	"linux/arm64": {
		"octez-node":     {123780132, "48e7e506d1f8df21c3e5303060a3242ecdff9843a9d5a4a7ec4c61c017fa4c32", "0fa045326f6bee5e30d6ca6d3d35539dc6fb9c67e3ca3e8210c39c33d87bb32b"},
		"octez-dal-node": {129199076, "78076cc0eea38783ab9e9c5babc8e3b009049f87d3086f8fd591adb6a70e5d41", "5dc650b994e377f940359f8ffa6490a4b88d0d7b7c4ff541800b02fc252e9afa"},
		"octez-client":   {194093064, "0a2b08cca5b6e01b612f9e7d09ac74a2b1d761a492905f60776b3be1e44ce7a6", "a3f51817d54995ff8b41afecf594cfa18b56af5045cd528011533a58e9f943ce"},
		"octez-baker":    {151129216, "435c6e6366738403eb8e82c8f877f35bdc1adb380c6a7482a01a891192d822be", "968a03c7f2b9ffb55090dbed8b657f474f75b1b84f667cf54807bc5b994856de"},
		"octez-accuser":  {92999176, "ad958fe107ec6d7a27bd598fcfd21e8836a183827fb4599a348084b9094d2e82", "8e28cd5cdb36983a87f58bf88d77368d2ce0450503b289591fa8c86465b7e14b"},
		"octez-signer":   {37562772, "64c46b61cb0f076f284b8d7b91d3df5937dd34ccc7ddda6939503fbf8201a430", "5c7f5cdc611b3810611faa9e99b24ad0538b25b4ad3e424ea40c51e74938e3c2"},
	},
	"darwin/amd64": {
		"octez-node":     {96124231, "0c831b14274aa5c145712130bf5dad53f1a7dee5bea767504b3952c56e86e5fc", ""},
		"octez-dal-node": {52091273, "7dc17c0b5f90c5853eac8b497027d6b4e38504c57a701efdde676f27555cee42", ""},
		"octez-client":   {263522147, "4bb22a6846e1b61c3a0daf32892dfa899deeb02ce02d68d2566aa0c9f587780c", ""},
		"octez-baker":    {111278571, "e9b7b3b17042948a81079986b88cacf8ea8c44fa32307f9bcc51acd2dfec838d", ""},
		"octez-signer":   {19373935, "f5fd5a29e7e6fb2674dd8e343faa2708ef8273b344823607d5fc42da7efb1a54", ""},
	},
	"darwin/arm64": {
		"octez-node":     {102349470, "9f75809734b70bf671d243ba5e24c65ef9e5f99dfe925c67ee482a9622eec675", ""},
		"octez-dal-node": {55296107, "d2c0eab5cc726ab07e1093e0c21076946f51c04b18d5bb51ff370728819d18aa", ""},
		"octez-client":   {286108340, "247605618c6c95d1e72c0125b694a7e322f90b58d180adc5211be9cfe4655d57", ""},
		"octez-baker":    {118068280, "f4e39bac35356861e1bf684976a307d27f7a7b388e69c23bd9e258d276542aad", ""},
		"octez-signer":   {20220357, "9be767f339b6fcd71b1d187002140bcb6ab809bfd7df53e8e483fbf91a30bc33", ""},
	},
}

// В macOS архивы и исполняемые файлы имеют разные SHA-256.
// Проверяем также извлечённые файлы во время обновления Octez.
var macPrograms = map[string]map[string]pin{
	"darwin/amd64": {
		"octez-node":     {315466640, "628aa91ba42fb909cf588fb5b732667b97484bd7cc67fdcef074bbe685b733fe", ""},
		"octez-dal-node": {163839632, "cff69d7e829271b3aab4aca482951ff7df485a8fb6fb5acdb2a1d4bc90bc91f2", ""},
		"octez-client":   {256678768, "54f7bfc08807628125b23097252e53ac41de7d5dc07dee54b75fb19d42f45eea", ""},
		"octez-baker":    {191461168, "29775a9146fc91ffc61fbd86b67235495594f1f4b0e603203ff15ad6441eabc3", ""},
		"octez-accuser":  {125562752, "332dd36a01a8015a3c75f085a399202248b965898e373d3d25775550d5fec3ed", ""},
	},
	"darwin/arm64": {
		"octez-node":     {323217976, "91799bd4f688e9bcb57056fa100513d26ef6421763e1ccd82b78c1b41e3b90da", ""},
		"octez-dal-node": {166505296, "a7f99ed6cb58a2331a41bddac873fd95865b3b844e4e5a91edcfd9fcc21ddda2", ""},
		"octez-client":   {267068432, "af55f041a61bce8fa4f85a87379bb03e9c1fd51e1d0a633dd6aea0f0b7d730f3", ""},
		"octez-baker":    {195040248, "0e289e0cd150d4fef2e8dbc9d5c86fb7a5904cff5739577035823bc523c5ccbd", ""},
		"octez-accuser":  {127140784, "a0cb314d95f0e4d2aa6de88e85bdc008807f540e93f6cb3d3789cc2359075102", ""},
	},
}
