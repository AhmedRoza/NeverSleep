package main

// The Windows network-interface row, laid out exactly as netioapi.h documents it.
// It lives in a file without a build tag so the layout can be checked on any machine: the
// sampler refuses to run if the size or the InOctets offset ever stop matching.

type mibIfRow2 struct {
	InterfaceLuid            uint64
	InterfaceIndex           uint32
	InterfaceGuid            [16]byte
	Alias                    [257]uint16
	Description              [257]uint16
	PhysicalAddressLength    uint32
	PhysicalAddress          [32]byte
	PermanentPhysicalAddress [32]byte
	Mtu                      uint32
	Type                     uint32
	TunnelType               uint32
	MediaType                uint32
	PhysicalMediumType       uint32
	AccessType               uint32
	DirectionType            uint32
	Flags                    byte
	_                        [3]byte
	OperStatus               uint32
	AdminStatus              uint32
	MediaConnectState        uint32
	NetworkGuid              [16]byte
	ConnectionType           uint32
	_                        [4]byte
	TransmitLinkSpeed        uint64
	ReceiveLinkSpeed         uint64
	InOctets                 uint64
	InUcastPkts              uint64
	InNUcastPkts             uint64
	InDiscards               uint64
	InErrors                 uint64
	InUnknownProtos          uint64
	InUcastOctets            uint64
	InMulticastOctets        uint64
	InBroadcastOctets        uint64
	OutOctets                uint64
	OutUcastPkts             uint64
	OutNUcastPkts            uint64
	OutDiscards              uint64
	OutErrors                uint64
	OutUcastOctets           uint64
	OutMulticastOctets       uint64
	OutBroadcastOctets       uint64
	OutQLen                  uint64
}

type mibIfTable2 struct {
	NumEntries uint32
	_          uint32
	Table      [1]mibIfRow2
}

const (
	mibIfRow2Size       = 1352
	mibIfInOctetsOffset = 1208
	ifTypeLoopback      = 24
)
