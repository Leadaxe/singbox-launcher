package daemon

import (
	reflect "reflect"
	sync "sync"
	unsafe "unsafe"

	protoreflect "google.golang.org/protobuf/reflect/protoreflect"
	protoimpl "google.golang.org/protobuf/runtime/protoimpl"
	emptypb "google.golang.org/protobuf/types/known/emptypb"
)

const (
	// Verify that this generated code is sufficiently up-to-date.
	_ = protoimpl.EnforceVersion(20 - protoimpl.MinVersion)
	// Verify that runtime/protoimpl is sufficiently up-to-date.
	_ = protoimpl.EnforceVersion(protoimpl.MaxVersion - 20)
)

type LogLevel int32

const (
	LogLevel_PANIC LogLevel = 0
	LogLevel_FATAL LogLevel = 1
	LogLevel_ERROR LogLevel = 2
	LogLevel_WARN  LogLevel = 3
	LogLevel_INFO  LogLevel = 4
	LogLevel_DEBUG LogLevel = 5
	LogLevel_TRACE LogLevel = 6
)

// Enum value maps for LogLevel.
var (
	LogLevel_name = map[int32]string{
		0: "PANIC",
		1: "FATAL",
		2: "ERROR",
		3: "WARN",
		4: "INFO",
		5: "DEBUG",
		6: "TRACE",
	}
	LogLevel_value = map[string]int32{
		"PANIC": 0,
		"FATAL": 1,
		"ERROR": 2,
		"WARN":  3,
		"INFO":  4,
		"DEBUG": 5,
		"TRACE": 6,
	}
)

func (x LogLevel) Enum() *LogLevel {
	p := new(LogLevel)
	*p = x
	return p
}

func (x LogLevel) String() string {
	return protoimpl.X.EnumStringOf(x.Descriptor(), protoreflect.EnumNumber(x))
}

func (LogLevel) Descriptor() protoreflect.EnumDescriptor {
	return file_daemon_started_service_proto_enumTypes[0].Descriptor()
}

func (LogLevel) Type() protoreflect.EnumType {
	return &file_daemon_started_service_proto_enumTypes[0]
}

func (x LogLevel) Number() protoreflect.EnumNumber {
	return protoreflect.EnumNumber(x)
}

// Deprecated: Use LogLevel.Descriptor instead.
func (LogLevel) EnumDescriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{0}
}

type ConnectionEventType int32

const (
	ConnectionEventType_CONNECTION_EVENT_NEW    ConnectionEventType = 0
	ConnectionEventType_CONNECTION_EVENT_UPDATE ConnectionEventType = 1
	ConnectionEventType_CONNECTION_EVENT_CLOSED ConnectionEventType = 2
	// lx:begin SPEC 189 — only for a client that set includeRefused
	ConnectionEventType_CONNECTION_EVENT_REFUSED         ConnectionEventType = 100 // a refusal, new or updated: the connection replaces the one with this id
	ConnectionEventType_CONNECTION_EVENT_REFUSED_REMOVED ConnectionEventType = 101 // the core has replaced this refusal with a newer one
)

// Enum value maps for ConnectionEventType.
var (
	ConnectionEventType_name = map[int32]string{
		0:   "CONNECTION_EVENT_NEW",
		1:   "CONNECTION_EVENT_UPDATE",
		2:   "CONNECTION_EVENT_CLOSED",
		100: "CONNECTION_EVENT_REFUSED",
		101: "CONNECTION_EVENT_REFUSED_REMOVED",
	}
	ConnectionEventType_value = map[string]int32{
		"CONNECTION_EVENT_NEW":             0,
		"CONNECTION_EVENT_UPDATE":          1,
		"CONNECTION_EVENT_CLOSED":          2,
		"CONNECTION_EVENT_REFUSED":         100,
		"CONNECTION_EVENT_REFUSED_REMOVED": 101,
	}
)

func (x ConnectionEventType) Enum() *ConnectionEventType {
	p := new(ConnectionEventType)
	*p = x
	return p
}

func (x ConnectionEventType) String() string {
	return protoimpl.X.EnumStringOf(x.Descriptor(), protoreflect.EnumNumber(x))
}

func (ConnectionEventType) Descriptor() protoreflect.EnumDescriptor {
	return file_daemon_started_service_proto_enumTypes[1].Descriptor()
}

func (ConnectionEventType) Type() protoreflect.EnumType {
	return &file_daemon_started_service_proto_enumTypes[1]
}

func (x ConnectionEventType) Number() protoreflect.EnumNumber {
	return protoreflect.EnumNumber(x)
}

// Deprecated: Use ConnectionEventType.Descriptor instead.
func (ConnectionEventType) EnumDescriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{1}
}

type USBDeviceState int32

const (
	USBDeviceState_USB_DEVICE_STATE_IDLE        USBDeviceState = 0
	USBDeviceState_USB_DEVICE_STATE_ATTACHED    USBDeviceState = 1
	USBDeviceState_USB_DEVICE_STATE_UNAVAILABLE USBDeviceState = 2
)

// Enum value maps for USBDeviceState.
var (
	USBDeviceState_name = map[int32]string{
		0: "USB_DEVICE_STATE_IDLE",
		1: "USB_DEVICE_STATE_ATTACHED",
		2: "USB_DEVICE_STATE_UNAVAILABLE",
	}
	USBDeviceState_value = map[string]int32{
		"USB_DEVICE_STATE_IDLE":        0,
		"USB_DEVICE_STATE_ATTACHED":    1,
		"USB_DEVICE_STATE_UNAVAILABLE": 2,
	}
)

func (x USBDeviceState) Enum() *USBDeviceState {
	p := new(USBDeviceState)
	*p = x
	return p
}

func (x USBDeviceState) String() string {
	return protoimpl.X.EnumStringOf(x.Descriptor(), protoreflect.EnumNumber(x))
}

func (USBDeviceState) Descriptor() protoreflect.EnumDescriptor {
	return file_daemon_started_service_proto_enumTypes[2].Descriptor()
}

func (USBDeviceState) Type() protoreflect.EnumType {
	return &file_daemon_started_service_proto_enumTypes[2]
}

func (x USBDeviceState) Number() protoreflect.EnumNumber {
	return protoreflect.EnumNumber(x)
}

// Deprecated: Use USBDeviceState.Descriptor instead.
func (USBDeviceState) EnumDescriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{2}
}

type USBBackend int32

const (
	USBBackend_USB_BACKEND_UNSPECIFIED     USBBackend = 0
	USBBackend_USB_BACKEND_LINUX_SYSFS     USBBackend = 1
	USBBackend_USB_BACKEND_DYNAMIC         USBBackend = 2
	USBBackend_USB_BACKEND_DARWIN_IOKIT    USBBackend = 3
	USBBackend_USB_BACKEND_WINDOWS_VBOXUSB USBBackend = 4
)

// Enum value maps for USBBackend.
var (
	USBBackend_name = map[int32]string{
		0: "USB_BACKEND_UNSPECIFIED",
		1: "USB_BACKEND_LINUX_SYSFS",
		2: "USB_BACKEND_DYNAMIC",
		3: "USB_BACKEND_DARWIN_IOKIT",
		4: "USB_BACKEND_WINDOWS_VBOXUSB",
	}
	USBBackend_value = map[string]int32{
		"USB_BACKEND_UNSPECIFIED":     0,
		"USB_BACKEND_LINUX_SYSFS":     1,
		"USB_BACKEND_DYNAMIC":         2,
		"USB_BACKEND_DARWIN_IOKIT":    3,
		"USB_BACKEND_WINDOWS_VBOXUSB": 4,
	}
)

func (x USBBackend) Enum() *USBBackend {
	p := new(USBBackend)
	*p = x
	return p
}

func (x USBBackend) String() string {
	return protoimpl.X.EnumStringOf(x.Descriptor(), protoreflect.EnumNumber(x))
}

func (USBBackend) Descriptor() protoreflect.EnumDescriptor {
	return file_daemon_started_service_proto_enumTypes[3].Descriptor()
}

func (USBBackend) Type() protoreflect.EnumType {
	return &file_daemon_started_service_proto_enumTypes[3]
}

func (x USBBackend) Number() protoreflect.EnumNumber {
	return protoreflect.EnumNumber(x)
}

// Deprecated: Use USBBackend.Descriptor instead.
func (USBBackend) EnumDescriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{3}
}

type ConnectionTestDepth int32

const (
	ConnectionTestDepth_DEPTH_HTTP    ConnectionTestDepth = 0 // the full path up to the HTTP response
	ConnectionTestDepth_DEPTH_DNS     ConnectionTestDepth = 1 // only the app's DNS queries (implies appDNS)
	ConnectionTestDepth_DEPTH_ROUTE   ConnectionTestDepth = 2 // DNS (if appDNS) + rule, group and node selection; nothing is dialed
	ConnectionTestDepth_DEPTH_CONNECT ConnectionTestDepth = 3 // up to an established tunnel, no request to the target
)

// Enum value maps for ConnectionTestDepth.
var (
	ConnectionTestDepth_name = map[int32]string{
		0: "DEPTH_HTTP",
		1: "DEPTH_DNS",
		2: "DEPTH_ROUTE",
		3: "DEPTH_CONNECT",
	}
	ConnectionTestDepth_value = map[string]int32{
		"DEPTH_HTTP":    0,
		"DEPTH_DNS":     1,
		"DEPTH_ROUTE":   2,
		"DEPTH_CONNECT": 3,
	}
)

func (x ConnectionTestDepth) Enum() *ConnectionTestDepth {
	p := new(ConnectionTestDepth)
	*p = x
	return p
}

func (x ConnectionTestDepth) String() string {
	return protoimpl.X.EnumStringOf(x.Descriptor(), protoreflect.EnumNumber(x))
}

func (ConnectionTestDepth) Descriptor() protoreflect.EnumDescriptor {
	return file_daemon_started_service_proto_enumTypes[4].Descriptor()
}

func (ConnectionTestDepth) Type() protoreflect.EnumType {
	return &file_daemon_started_service_proto_enumTypes[4]
}

func (x ConnectionTestDepth) Number() protoreflect.EnumNumber {
	return protoreflect.EnumNumber(x)
}

// Deprecated: Use ConnectionTestDepth.Descriptor instead.
func (ConnectionTestDepth) EnumDescriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{4}
}

type ConnectionTestStageResult int32

const (
	ConnectionTestStageResult_STAGE_RUNNING       ConnectionTestStageResult = 0
	ConnectionTestStageResult_STAGE_OK            ConnectionTestStageResult = 1
	ConnectionTestStageResult_STAGE_FAILED        ConnectionTestStageResult = 2
	ConnectionTestStageResult_STAGE_SKIPPED       ConnectionTestStageResult = 3 // not run: an earlier stage failed or the depth does not reach it
	ConnectionTestStageResult_STAGE_REUSED        ConnectionTestStageResult = 4 // not run: something ready was used (cache, live connection, tunnel already up)
	ConnectionTestStageResult_STAGE_NO_ACK        ConnectionTestStageResult = 5 // run, but the protocol does not confirm its success
	ConnectionTestStageResult_STAGE_NOT_EVALUATED ConnectionTestStageResult = 6 // not computed: data was missing (e.g. the address is unknown)
)

// Enum value maps for ConnectionTestStageResult.
var (
	ConnectionTestStageResult_name = map[int32]string{
		0: "STAGE_RUNNING",
		1: "STAGE_OK",
		2: "STAGE_FAILED",
		3: "STAGE_SKIPPED",
		4: "STAGE_REUSED",
		5: "STAGE_NO_ACK",
		6: "STAGE_NOT_EVALUATED",
	}
	ConnectionTestStageResult_value = map[string]int32{
		"STAGE_RUNNING":       0,
		"STAGE_OK":            1,
		"STAGE_FAILED":        2,
		"STAGE_SKIPPED":       3,
		"STAGE_REUSED":        4,
		"STAGE_NO_ACK":        5,
		"STAGE_NOT_EVALUATED": 6,
	}
)

func (x ConnectionTestStageResult) Enum() *ConnectionTestStageResult {
	p := new(ConnectionTestStageResult)
	*p = x
	return p
}

func (x ConnectionTestStageResult) String() string {
	return protoimpl.X.EnumStringOf(x.Descriptor(), protoreflect.EnumNumber(x))
}

func (ConnectionTestStageResult) Descriptor() protoreflect.EnumDescriptor {
	return file_daemon_started_service_proto_enumTypes[5].Descriptor()
}

func (ConnectionTestStageResult) Type() protoreflect.EnumType {
	return &file_daemon_started_service_proto_enumTypes[5]
}

func (x ConnectionTestStageResult) Number() protoreflect.EnumNumber {
	return protoreflect.EnumNumber(x)
}

// Deprecated: Use ConnectionTestStageResult.Descriptor instead.
func (ConnectionTestStageResult) EnumDescriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{5}
}

type ConnectionTestFindingLevel int32

const (
	ConnectionTestFindingLevel_FINDING_INFO    ConnectionTestFindingLevel = 0
	ConnectionTestFindingLevel_FINDING_WARNING ConnectionTestFindingLevel = 1
	ConnectionTestFindingLevel_FINDING_PROBLEM ConnectionTestFindingLevel = 2
)

// Enum value maps for ConnectionTestFindingLevel.
var (
	ConnectionTestFindingLevel_name = map[int32]string{
		0: "FINDING_INFO",
		1: "FINDING_WARNING",
		2: "FINDING_PROBLEM",
	}
	ConnectionTestFindingLevel_value = map[string]int32{
		"FINDING_INFO":    0,
		"FINDING_WARNING": 1,
		"FINDING_PROBLEM": 2,
	}
)

func (x ConnectionTestFindingLevel) Enum() *ConnectionTestFindingLevel {
	p := new(ConnectionTestFindingLevel)
	*p = x
	return p
}

func (x ConnectionTestFindingLevel) String() string {
	return protoimpl.X.EnumStringOf(x.Descriptor(), protoreflect.EnumNumber(x))
}

func (ConnectionTestFindingLevel) Descriptor() protoreflect.EnumDescriptor {
	return file_daemon_started_service_proto_enumTypes[6].Descriptor()
}

func (ConnectionTestFindingLevel) Type() protoreflect.EnumType {
	return &file_daemon_started_service_proto_enumTypes[6]
}

func (x ConnectionTestFindingLevel) Number() protoreflect.EnumNumber {
	return protoreflect.EnumNumber(x)
}

// Deprecated: Use ConnectionTestFindingLevel.Descriptor instead.
func (ConnectionTestFindingLevel) EnumDescriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{6}
}

// SPEC 115 — which path magicsock would use for a peer right now.
type TailscalePeerPath int32

const (
	TailscalePeerPath_TAILSCALE_PEER_PATH_NONE       TailscalePeerPath = 0 // never sent to the peer; no path chosen
	TailscalePeerPath_TAILSCALE_PEER_PATH_DIRECT     TailscalePeerPath = 1 // direct UDP, see TailscalePeer.endpoint
	TailscalePeerPath_TAILSCALE_PEER_PATH_PEER_RELAY TailscalePeerPath = 2 // via a peer relay, see TailscalePeer.peerRelay
	TailscalePeerPath_TAILSCALE_PEER_PATH_DERP       TailscalePeerPath = 3 // via DERP, see TailscalePeer.derpRegionCode
)

// Enum value maps for TailscalePeerPath.
var (
	TailscalePeerPath_name = map[int32]string{
		0: "TAILSCALE_PEER_PATH_NONE",
		1: "TAILSCALE_PEER_PATH_DIRECT",
		2: "TAILSCALE_PEER_PATH_PEER_RELAY",
		3: "TAILSCALE_PEER_PATH_DERP",
	}
	TailscalePeerPath_value = map[string]int32{
		"TAILSCALE_PEER_PATH_NONE":       0,
		"TAILSCALE_PEER_PATH_DIRECT":     1,
		"TAILSCALE_PEER_PATH_PEER_RELAY": 2,
		"TAILSCALE_PEER_PATH_DERP":       3,
	}
)

func (x TailscalePeerPath) Enum() *TailscalePeerPath {
	p := new(TailscalePeerPath)
	*p = x
	return p
}

func (x TailscalePeerPath) String() string {
	return protoimpl.X.EnumStringOf(x.Descriptor(), protoreflect.EnumNumber(x))
}

func (TailscalePeerPath) Descriptor() protoreflect.EnumDescriptor {
	return file_daemon_started_service_proto_enumTypes[7].Descriptor()
}

func (TailscalePeerPath) Type() protoreflect.EnumType {
	return &file_daemon_started_service_proto_enumTypes[7]
}

func (x TailscalePeerPath) Number() protoreflect.EnumNumber {
	return protoreflect.EnumNumber(x)
}

// Deprecated: Use TailscalePeerPath.Descriptor instead.
func (TailscalePeerPath) EnumDescriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{7}
}

type ServiceStatus_Type int32

const (
	ServiceStatus_IDLE     ServiceStatus_Type = 0
	ServiceStatus_STARTING ServiceStatus_Type = 1
	ServiceStatus_STARTED  ServiceStatus_Type = 2
	ServiceStatus_STOPPING ServiceStatus_Type = 3
	ServiceStatus_FATAL    ServiceStatus_Type = 4
)

// Enum value maps for ServiceStatus_Type.
var (
	ServiceStatus_Type_name = map[int32]string{
		0: "IDLE",
		1: "STARTING",
		2: "STARTED",
		3: "STOPPING",
		4: "FATAL",
	}
	ServiceStatus_Type_value = map[string]int32{
		"IDLE":     0,
		"STARTING": 1,
		"STARTED":  2,
		"STOPPING": 3,
		"FATAL":    4,
	}
)

func (x ServiceStatus_Type) Enum() *ServiceStatus_Type {
	p := new(ServiceStatus_Type)
	*p = x
	return p
}

func (x ServiceStatus_Type) String() string {
	return protoimpl.X.EnumStringOf(x.Descriptor(), protoreflect.EnumNumber(x))
}

func (ServiceStatus_Type) Descriptor() protoreflect.EnumDescriptor {
	return file_daemon_started_service_proto_enumTypes[8].Descriptor()
}

func (ServiceStatus_Type) Type() protoreflect.EnumType {
	return &file_daemon_started_service_proto_enumTypes[8]
}

func (x ServiceStatus_Type) Number() protoreflect.EnumNumber {
	return protoreflect.EnumNumber(x)
}

// Deprecated: Use ServiceStatus_Type.Descriptor instead.
func (ServiceStatus_Type) EnumDescriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{1, 0}
}

type Version struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Version       string                 `protobuf:"bytes,1,opt,name=version,proto3" json:"version,omitempty"`
	ApiVersion    int32                  `protobuf:"varint,2,opt,name=apiVersion,proto3" json:"apiVersion,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *Version) Reset() {
	*x = Version{}
	mi := &file_daemon_started_service_proto_msgTypes[0]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *Version) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*Version) ProtoMessage() {}

func (x *Version) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[0]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use Version.ProtoReflect.Descriptor instead.
func (*Version) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{0}
}

func (x *Version) GetVersion() string {
	if x != nil {
		return x.Version
	}
	return ""
}

func (x *Version) GetApiVersion() int32 {
	if x != nil {
		return x.ApiVersion
	}
	return 0
}

type ServiceStatus struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Status        ServiceStatus_Type     `protobuf:"varint,1,opt,name=status,proto3,enum=daemon.ServiceStatus_Type" json:"status,omitempty"`
	ErrorMessage  string                 `protobuf:"bytes,2,opt,name=errorMessage,proto3" json:"errorMessage,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *ServiceStatus) Reset() {
	*x = ServiceStatus{}
	mi := &file_daemon_started_service_proto_msgTypes[1]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ServiceStatus) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ServiceStatus) ProtoMessage() {}

func (x *ServiceStatus) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[1]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use ServiceStatus.ProtoReflect.Descriptor instead.
func (*ServiceStatus) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{1}
}

func (x *ServiceStatus) GetStatus() ServiceStatus_Type {
	if x != nil {
		return x.Status
	}
	return ServiceStatus_IDLE
}

func (x *ServiceStatus) GetErrorMessage() string {
	if x != nil {
		return x.ErrorMessage
	}
	return ""
}

type SubscribeStatusRequest struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Interval      int64                  `protobuf:"varint,1,opt,name=interval,proto3" json:"interval,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *SubscribeStatusRequest) Reset() {
	*x = SubscribeStatusRequest{}
	mi := &file_daemon_started_service_proto_msgTypes[2]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *SubscribeStatusRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*SubscribeStatusRequest) ProtoMessage() {}

func (x *SubscribeStatusRequest) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[2]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use SubscribeStatusRequest.ProtoReflect.Descriptor instead.
func (*SubscribeStatusRequest) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{2}
}

func (x *SubscribeStatusRequest) GetInterval() int64 {
	if x != nil {
		return x.Interval
	}
	return 0
}

type Log struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Messages      []*Log_Message         `protobuf:"bytes,1,rep,name=messages,proto3" json:"messages,omitempty"`
	Reset_        bool                   `protobuf:"varint,2,opt,name=reset,proto3" json:"reset,omitempty"`
	DefaultLevel  *LogLevel              `protobuf:"varint,3,opt,name=defaultLevel,proto3,enum=daemon.LogLevel,oneof" json:"defaultLevel,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *Log) Reset() {
	*x = Log{}
	mi := &file_daemon_started_service_proto_msgTypes[3]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *Log) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*Log) ProtoMessage() {}

func (x *Log) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[3]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use Log.ProtoReflect.Descriptor instead.
func (*Log) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{3}
}

func (x *Log) GetMessages() []*Log_Message {
	if x != nil {
		return x.Messages
	}
	return nil
}

func (x *Log) GetReset_() bool {
	if x != nil {
		return x.Reset_
	}
	return false
}

func (x *Log) GetDefaultLevel() LogLevel {
	if x != nil && x.DefaultLevel != nil {
		return *x.DefaultLevel
	}
	return LogLevel_PANIC
}

type DefaultLogLevel struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Level         LogLevel               `protobuf:"varint,1,opt,name=level,proto3,enum=daemon.LogLevel" json:"level,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *DefaultLogLevel) Reset() {
	*x = DefaultLogLevel{}
	mi := &file_daemon_started_service_proto_msgTypes[4]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *DefaultLogLevel) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*DefaultLogLevel) ProtoMessage() {}

func (x *DefaultLogLevel) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[4]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use DefaultLogLevel.ProtoReflect.Descriptor instead.
func (*DefaultLogLevel) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{4}
}

func (x *DefaultLogLevel) GetLevel() LogLevel {
	if x != nil {
		return x.Level
	}
	return LogLevel_PANIC
}

type Status struct {
	state            protoimpl.MessageState `protogen:"open.v1"`
	Memory           uint64                 `protobuf:"varint,1,opt,name=memory,proto3" json:"memory,omitempty"`
	Goroutines       int32                  `protobuf:"varint,2,opt,name=goroutines,proto3" json:"goroutines,omitempty"`
	ConnectionsIn    int32                  `protobuf:"varint,3,opt,name=connectionsIn,proto3" json:"connectionsIn,omitempty"`
	ConnectionsOut   int32                  `protobuf:"varint,4,opt,name=connectionsOut,proto3" json:"connectionsOut,omitempty"`
	TrafficAvailable bool                   `protobuf:"varint,5,opt,name=trafficAvailable,proto3" json:"trafficAvailable,omitempty"`
	Uplink           int64                  `protobuf:"varint,6,opt,name=uplink,proto3" json:"uplink,omitempty"`
	Downlink         int64                  `protobuf:"varint,7,opt,name=downlink,proto3" json:"downlink,omitempty"`
	UplinkTotal      int64                  `protobuf:"varint,8,opt,name=uplinkTotal,proto3" json:"uplinkTotal,omitempty"`
	DownlinkTotal    int64                  `protobuf:"varint,9,opt,name=downlinkTotal,proto3" json:"downlinkTotal,omitempty"`
	// lx: SPEC 148 — memory held by the Go runtime (runtime/metrics total − released),
	// the quantity debug.SetMemoryLimit governs; `memory` stays the process RSS.
	MemoryRuntime uint64 `protobuf:"varint,10,opt,name=memoryRuntime,proto3" json:"memoryRuntime,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *Status) Reset() {
	*x = Status{}
	mi := &file_daemon_started_service_proto_msgTypes[5]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *Status) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*Status) ProtoMessage() {}

func (x *Status) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[5]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use Status.ProtoReflect.Descriptor instead.
func (*Status) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{5}
}

func (x *Status) GetMemory() uint64 {
	if x != nil {
		return x.Memory
	}
	return 0
}

func (x *Status) GetGoroutines() int32 {
	if x != nil {
		return x.Goroutines
	}
	return 0
}

func (x *Status) GetConnectionsIn() int32 {
	if x != nil {
		return x.ConnectionsIn
	}
	return 0
}

func (x *Status) GetConnectionsOut() int32 {
	if x != nil {
		return x.ConnectionsOut
	}
	return 0
}

func (x *Status) GetTrafficAvailable() bool {
	if x != nil {
		return x.TrafficAvailable
	}
	return false
}

func (x *Status) GetUplink() int64 {
	if x != nil {
		return x.Uplink
	}
	return 0
}

func (x *Status) GetDownlink() int64 {
	if x != nil {
		return x.Downlink
	}
	return 0
}

func (x *Status) GetUplinkTotal() int64 {
	if x != nil {
		return x.UplinkTotal
	}
	return 0
}

func (x *Status) GetDownlinkTotal() int64 {
	if x != nil {
		return x.DownlinkTotal
	}
	return 0
}

func (x *Status) GetMemoryRuntime() uint64 {
	if x != nil {
		return x.MemoryRuntime
	}
	return 0
}

type Groups struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Group         []*Group               `protobuf:"bytes,1,rep,name=group,proto3" json:"group,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *Groups) Reset() {
	*x = Groups{}
	mi := &file_daemon_started_service_proto_msgTypes[6]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *Groups) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*Groups) ProtoMessage() {}

func (x *Groups) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[6]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use Groups.ProtoReflect.Descriptor instead.
func (*Groups) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{6}
}

func (x *Groups) GetGroup() []*Group {
	if x != nil {
		return x.Group
	}
	return nil
}

type Group struct {
	state      protoimpl.MessageState `protogen:"open.v1"`
	Tag        string                 `protobuf:"bytes,1,opt,name=tag,proto3" json:"tag,omitempty"`
	Type       string                 `protobuf:"bytes,2,opt,name=type,proto3" json:"type,omitempty"`
	Selectable bool                   `protobuf:"varint,3,opt,name=selectable,proto3" json:"selectable,omitempty"`
	// The group's current node. For a selector and for urltest mode: fastest and failover
	// this is THE selected node. For urltest mode: balancer there is no single current node —
	// the field carries the last node the balancer happened to pick, so treat it as a hint
	// and read the full rotation state via GetPool. lx: SPEC 019 v2.
	Selected string       `protobuf:"bytes,4,opt,name=selected,proto3" json:"selected,omitempty"`
	IsExpand bool         `protobuf:"varint,5,opt,name=isExpand,proto3" json:"isExpand,omitempty"`
	Items    []*GroupItem `protobuf:"bytes,6,rep,name=items,proto3" json:"items,omitempty"`
	// urltest mode: "fastest" | "balancer" | "failover" (SPEC 168; before it "least_test" |
	// "round_robin" | "failover"). Empty for every non-urltest group (selector), so it
	// doubles as "is this group balanced at all" without probing GetPool — which is gated
	// behind the with_lx_command build tag. lx: SPEC 019 v2.
	Mode string `protobuf:"bytes,7,opt,name=mode,proto3" json:"mode,omitempty"`
	// The node UDP goes through, set only when it differs from selected: a urltest group
	// in mode: fastest selects the node for UDP apart, among the nodes that take UDP.
	// Empty in the other modes and for a selector. lx: SPEC 168.
	SelectedUdp string `protobuf:"bytes,8,opt,name=selected_udp,json=selectedUdp,proto3" json:"selected_udp,omitempty"`
	// The fields from tolerance to last_check_time are filled by GetGroup only; the
	// lean list of GetGroups / SubscribeGroups leaves them empty (SPEC 168 §6.1).
	//
	// urltest mode: fastest — the tolerance in ms; 0 in the other modes and in the hold.
	// lx: SPEC 168.
	Tolerance int32 `protobuf:"varint,9,opt,name=tolerance,proto3" json:"tolerance,omitempty"`
	// urltest mode: fastest with tolerance: false — the group holds its node until it
	// dies or gets penalized. lx: SPEC 168.
	Hold bool `protobuf:"varint,10,opt,name=hold,proto3" json:"hold,omitempty"`
	// The interval of the runs of a urltest group, in seconds; the penalties of a
	// member halve once per interval. 0 for a selector. lx: SPEC 168.
	IntervalSeconds int64 `protobuf:"varint,11,opt,name=interval_seconds,json=intervalSeconds,proto3" json:"interval_seconds,omitempty"`
	// A run of the urltest group is in flight. lx: SPEC 168.
	CheckRunning bool `protobuf:"varint,12,opt,name=check_running,json=checkRunning,proto3" json:"check_running,omitempty"`
	// The run in flight is forced (a manual test, a network change, the valve).
	// lx: SPEC 168.
	CheckForced bool `protobuf:"varint,13,opt,name=check_forced,json=checkForced,proto3" json:"check_forced,omitempty"`
	// The run in flight moved the selection urgently: the selected node had no
	// history (died or cold start). Only in mode: fastest. lx: SPEC 168.
	CheckUrgent bool `protobuf:"varint,14,opt,name=check_urgent,json=checkUrgent,proto3" json:"check_urgent,omitempty"`
	// The end of the last check, unix seconds; 0 before the first. In mode: fastest the
	// run over every member; in the hold that run or the scheduled check of the held
	// members, whichever ended later; in failover and balancer their scheduled or
	// forced run (a tick skipped as too soon and a complaint do not count). lx: SPEC 168.
	LastCheckTime int64 `protobuf:"varint,15,opt,name=last_check_time,json=lastCheckTime,proto3" json:"last_check_time,omitempty"`
	// The number of members of the group. items of GetGroups / SubscribeGroups carry
	// at most 10 of them (selected first, then selected_udp, then the rest in config
	// order); GetGroup carries them all. lx: SPEC 168.
	ItemsTotal int32 `protobuf:"varint,16,opt,name=items_total,json=itemsTotal,proto3" json:"items_total,omitempty"`
	// urltest mode: balancer — the number of nodes in the rotation pool now (the
	// composition is GetPool); 0 in the other modes and for a selector. lx: SPEC 168.
	PoolSize      int32 `protobuf:"varint,17,opt,name=pool_size,json=poolSize,proto3" json:"pool_size,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *Group) Reset() {
	*x = Group{}
	mi := &file_daemon_started_service_proto_msgTypes[7]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *Group) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*Group) ProtoMessage() {}

func (x *Group) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[7]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use Group.ProtoReflect.Descriptor instead.
func (*Group) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{7}
}

func (x *Group) GetTag() string {
	if x != nil {
		return x.Tag
	}
	return ""
}

func (x *Group) GetType() string {
	if x != nil {
		return x.Type
	}
	return ""
}

func (x *Group) GetSelectable() bool {
	if x != nil {
		return x.Selectable
	}
	return false
}

func (x *Group) GetSelected() string {
	if x != nil {
		return x.Selected
	}
	return ""
}

func (x *Group) GetIsExpand() bool {
	if x != nil {
		return x.IsExpand
	}
	return false
}

func (x *Group) GetItems() []*GroupItem {
	if x != nil {
		return x.Items
	}
	return nil
}

func (x *Group) GetMode() string {
	if x != nil {
		return x.Mode
	}
	return ""
}

func (x *Group) GetSelectedUdp() string {
	if x != nil {
		return x.SelectedUdp
	}
	return ""
}

func (x *Group) GetTolerance() int32 {
	if x != nil {
		return x.Tolerance
	}
	return 0
}

func (x *Group) GetHold() bool {
	if x != nil {
		return x.Hold
	}
	return false
}

func (x *Group) GetIntervalSeconds() int64 {
	if x != nil {
		return x.IntervalSeconds
	}
	return 0
}

func (x *Group) GetCheckRunning() bool {
	if x != nil {
		return x.CheckRunning
	}
	return false
}

func (x *Group) GetCheckForced() bool {
	if x != nil {
		return x.CheckForced
	}
	return false
}

func (x *Group) GetCheckUrgent() bool {
	if x != nil {
		return x.CheckUrgent
	}
	return false
}

func (x *Group) GetLastCheckTime() int64 {
	if x != nil {
		return x.LastCheckTime
	}
	return 0
}

func (x *Group) GetItemsTotal() int32 {
	if x != nil {
		return x.ItemsTotal
	}
	return 0
}

func (x *Group) GetPoolSize() int32 {
	if x != nil {
		return x.PoolSize
	}
	return 0
}

type GroupItem struct {
	state        protoimpl.MessageState `protogen:"open.v1"`
	Tag          string                 `protobuf:"bytes,1,opt,name=tag,proto3" json:"tag,omitempty"`
	Type         string                 `protobuf:"bytes,2,opt,name=type,proto3" json:"type,omitempty"`
	UrlTestTime  int64                  `protobuf:"varint,3,opt,name=urlTestTime,proto3" json:"urlTestTime,omitempty"`
	UrlTestDelay int32                  `protobuf:"varint,4,opt,name=urlTestDelay,proto3" json:"urlTestDelay,omitempty"`
	// WG/AWG endpoint state: never_built / building / up / asleep / torn_down /
	// down / disabled; a Tailscale endpoint: up / down / disabled / failed;
	// empty for every other outbound. Filled by GetOutbounds only. lx: SPEC 097,
	// disabled — SPEC 106, failed (the start failed) — SPEC 175.
	EndpointState string `protobuf:"bytes,5,opt,name=endpointState,proto3" json:"endpointState,omitempty"`
	// Seconds since the last dial through the endpoint; 0 for every other
	// outbound. lx: SPEC 097.
	IdleSinceSeconds int64 `protobuf:"varint,6,opt,name=idleSinceSeconds,proto3" json:"idleSinceSeconds,omitempty"`
	// The penalties of the member in its urltest group (mode: fastest), the halving
	// applied; from 3 the member is bad. Filled by GetGroup only.
	// lx: SPEC 168.
	Penalties     int32 `protobuf:"varint,8,opt,name=penalties,proto3" json:"penalties,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *GroupItem) Reset() {
	*x = GroupItem{}
	mi := &file_daemon_started_service_proto_msgTypes[8]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *GroupItem) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*GroupItem) ProtoMessage() {}

func (x *GroupItem) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[8]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use GroupItem.ProtoReflect.Descriptor instead.
func (*GroupItem) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{8}
}

func (x *GroupItem) GetTag() string {
	if x != nil {
		return x.Tag
	}
	return ""
}

func (x *GroupItem) GetType() string {
	if x != nil {
		return x.Type
	}
	return ""
}

func (x *GroupItem) GetUrlTestTime() int64 {
	if x != nil {
		return x.UrlTestTime
	}
	return 0
}

func (x *GroupItem) GetUrlTestDelay() int32 {
	if x != nil {
		return x.UrlTestDelay
	}
	return 0
}

func (x *GroupItem) GetEndpointState() string {
	if x != nil {
		return x.EndpointState
	}
	return ""
}

func (x *GroupItem) GetIdleSinceSeconds() int64 {
	if x != nil {
		return x.IdleSinceSeconds
	}
	return 0
}

func (x *GroupItem) GetPenalties() int32 {
	if x != nil {
		return x.Penalties
	}
	return 0
}

type URLTestRequest struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	OutboundTag   string                 `protobuf:"bytes,1,opt,name=outboundTag,proto3" json:"outboundTag,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *URLTestRequest) Reset() {
	*x = URLTestRequest{}
	mi := &file_daemon_started_service_proto_msgTypes[9]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *URLTestRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*URLTestRequest) ProtoMessage() {}

func (x *URLTestRequest) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[9]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use URLTestRequest.ProtoReflect.Descriptor instead.
func (*URLTestRequest) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{9}
}

func (x *URLTestRequest) GetOutboundTag() string {
	if x != nil {
		return x.OutboundTag
	}
	return ""
}

type SelectOutboundRequest struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	GroupTag      string                 `protobuf:"bytes,1,opt,name=groupTag,proto3" json:"groupTag,omitempty"`
	OutboundTag   string                 `protobuf:"bytes,2,opt,name=outboundTag,proto3" json:"outboundTag,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *SelectOutboundRequest) Reset() {
	*x = SelectOutboundRequest{}
	mi := &file_daemon_started_service_proto_msgTypes[10]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *SelectOutboundRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*SelectOutboundRequest) ProtoMessage() {}

func (x *SelectOutboundRequest) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[10]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use SelectOutboundRequest.ProtoReflect.Descriptor instead.
func (*SelectOutboundRequest) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{10}
}

func (x *SelectOutboundRequest) GetGroupTag() string {
	if x != nil {
		return x.GroupTag
	}
	return ""
}

func (x *SelectOutboundRequest) GetOutboundTag() string {
	if x != nil {
		return x.OutboundTag
	}
	return ""
}

type SetGroupExpandRequest struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	GroupTag      string                 `protobuf:"bytes,1,opt,name=groupTag,proto3" json:"groupTag,omitempty"`
	IsExpand      bool                   `protobuf:"varint,2,opt,name=isExpand,proto3" json:"isExpand,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *SetGroupExpandRequest) Reset() {
	*x = SetGroupExpandRequest{}
	mi := &file_daemon_started_service_proto_msgTypes[11]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *SetGroupExpandRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*SetGroupExpandRequest) ProtoMessage() {}

func (x *SetGroupExpandRequest) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[11]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use SetGroupExpandRequest.ProtoReflect.Descriptor instead.
func (*SetGroupExpandRequest) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{11}
}

func (x *SetGroupExpandRequest) GetGroupTag() string {
	if x != nil {
		return x.GroupTag
	}
	return ""
}

func (x *SetGroupExpandRequest) GetIsExpand() bool {
	if x != nil {
		return x.IsExpand
	}
	return false
}

type ClashMode struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Mode          string                 `protobuf:"bytes,3,opt,name=mode,proto3" json:"mode,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *ClashMode) Reset() {
	*x = ClashMode{}
	mi := &file_daemon_started_service_proto_msgTypes[12]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ClashMode) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ClashMode) ProtoMessage() {}

func (x *ClashMode) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[12]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use ClashMode.ProtoReflect.Descriptor instead.
func (*ClashMode) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{12}
}

func (x *ClashMode) GetMode() string {
	if x != nil {
		return x.Mode
	}
	return ""
}

type ClashModeStatus struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	ModeList      []string               `protobuf:"bytes,1,rep,name=modeList,proto3" json:"modeList,omitempty"`
	CurrentMode   string                 `protobuf:"bytes,2,opt,name=currentMode,proto3" json:"currentMode,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *ClashModeStatus) Reset() {
	*x = ClashModeStatus{}
	mi := &file_daemon_started_service_proto_msgTypes[13]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ClashModeStatus) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ClashModeStatus) ProtoMessage() {}

func (x *ClashModeStatus) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[13]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use ClashModeStatus.ProtoReflect.Descriptor instead.
func (*ClashModeStatus) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{13}
}

func (x *ClashModeStatus) GetModeList() []string {
	if x != nil {
		return x.ModeList
	}
	return nil
}

func (x *ClashModeStatus) GetCurrentMode() string {
	if x != nil {
		return x.CurrentMode
	}
	return ""
}

type SubscribeConnectionsRequest struct {
	state          protoimpl.MessageState `protogen:"open.v1"`
	Interval       int64                  `protobuf:"varint,1,opt,name=interval,proto3" json:"interval,omitempty"`
	IncludeRefused bool                   `protobuf:"varint,100,opt,name=includeRefused,proto3" json:"includeRefused,omitempty"` // lx: SPEC 189 — also send what reject rules ended
	unknownFields  protoimpl.UnknownFields
	sizeCache      protoimpl.SizeCache
}

func (x *SubscribeConnectionsRequest) Reset() {
	*x = SubscribeConnectionsRequest{}
	mi := &file_daemon_started_service_proto_msgTypes[14]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *SubscribeConnectionsRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*SubscribeConnectionsRequest) ProtoMessage() {}

func (x *SubscribeConnectionsRequest) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[14]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use SubscribeConnectionsRequest.ProtoReflect.Descriptor instead.
func (*SubscribeConnectionsRequest) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{14}
}

func (x *SubscribeConnectionsRequest) GetInterval() int64 {
	if x != nil {
		return x.Interval
	}
	return 0
}

func (x *SubscribeConnectionsRequest) GetIncludeRefused() bool {
	if x != nil {
		return x.IncludeRefused
	}
	return false
}

type ConnectionEvent struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Type          ConnectionEventType    `protobuf:"varint,1,opt,name=type,proto3,enum=daemon.ConnectionEventType" json:"type,omitempty"`
	Id            string                 `protobuf:"bytes,2,opt,name=id,proto3" json:"id,omitempty"`
	Connection    *Connection            `protobuf:"bytes,3,opt,name=connection,proto3" json:"connection,omitempty"`
	UplinkDelta   int64                  `protobuf:"varint,4,opt,name=uplinkDelta,proto3" json:"uplinkDelta,omitempty"`
	DownlinkDelta int64                  `protobuf:"varint,5,opt,name=downlinkDelta,proto3" json:"downlinkDelta,omitempty"`
	ClosedAt      int64                  `protobuf:"varint,6,opt,name=closedAt,proto3" json:"closedAt,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *ConnectionEvent) Reset() {
	*x = ConnectionEvent{}
	mi := &file_daemon_started_service_proto_msgTypes[15]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ConnectionEvent) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ConnectionEvent) ProtoMessage() {}

func (x *ConnectionEvent) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[15]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use ConnectionEvent.ProtoReflect.Descriptor instead.
func (*ConnectionEvent) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{15}
}

func (x *ConnectionEvent) GetType() ConnectionEventType {
	if x != nil {
		return x.Type
	}
	return ConnectionEventType_CONNECTION_EVENT_NEW
}

func (x *ConnectionEvent) GetId() string {
	if x != nil {
		return x.Id
	}
	return ""
}

func (x *ConnectionEvent) GetConnection() *Connection {
	if x != nil {
		return x.Connection
	}
	return nil
}

func (x *ConnectionEvent) GetUplinkDelta() int64 {
	if x != nil {
		return x.UplinkDelta
	}
	return 0
}

func (x *ConnectionEvent) GetDownlinkDelta() int64 {
	if x != nil {
		return x.DownlinkDelta
	}
	return 0
}

func (x *ConnectionEvent) GetClosedAt() int64 {
	if x != nil {
		return x.ClosedAt
	}
	return 0
}

type ConnectionEvents struct {
	state           protoimpl.MessageState `protogen:"open.v1"`
	Events          []*ConnectionEvent     `protobuf:"bytes,1,rep,name=events,proto3" json:"events,omitempty"`
	Reset_          bool                   `protobuf:"varint,2,opt,name=reset,proto3" json:"reset,omitempty"`
	RefusedIncluded bool                   `protobuf:"varint,100,opt,name=refusedIncluded,proto3" json:"refusedIncluded,omitempty"` // lx: SPEC 189 — set with reset by a core that honours includeRefused
	unknownFields   protoimpl.UnknownFields
	sizeCache       protoimpl.SizeCache
}

func (x *ConnectionEvents) Reset() {
	*x = ConnectionEvents{}
	mi := &file_daemon_started_service_proto_msgTypes[16]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ConnectionEvents) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ConnectionEvents) ProtoMessage() {}

func (x *ConnectionEvents) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[16]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use ConnectionEvents.ProtoReflect.Descriptor instead.
func (*ConnectionEvents) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{16}
}

func (x *ConnectionEvents) GetEvents() []*ConnectionEvent {
	if x != nil {
		return x.Events
	}
	return nil
}

func (x *ConnectionEvents) GetReset_() bool {
	if x != nil {
		return x.Reset_
	}
	return false
}

func (x *ConnectionEvents) GetRefusedIncluded() bool {
	if x != nil {
		return x.RefusedIncluded
	}
	return false
}

type Connection struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Id            string                 `protobuf:"bytes,1,opt,name=id,proto3" json:"id,omitempty"`
	Inbound       string                 `protobuf:"bytes,2,opt,name=inbound,proto3" json:"inbound,omitempty"`
	InboundType   string                 `protobuf:"bytes,3,opt,name=inboundType,proto3" json:"inboundType,omitempty"`
	IpVersion     int32                  `protobuf:"varint,4,opt,name=ipVersion,proto3" json:"ipVersion,omitempty"`
	Network       string                 `protobuf:"bytes,5,opt,name=network,proto3" json:"network,omitempty"`
	Source        string                 `protobuf:"bytes,6,opt,name=source,proto3" json:"source,omitempty"`
	Destination   string                 `protobuf:"bytes,7,opt,name=destination,proto3" json:"destination,omitempty"`
	Domain        string                 `protobuf:"bytes,8,opt,name=domain,proto3" json:"domain,omitempty"`
	Protocol      string                 `protobuf:"bytes,9,opt,name=protocol,proto3" json:"protocol,omitempty"`
	User          string                 `protobuf:"bytes,10,opt,name=user,proto3" json:"user,omitempty"`
	FromOutbound  string                 `protobuf:"bytes,11,opt,name=fromOutbound,proto3" json:"fromOutbound,omitempty"`
	CreatedAt     int64                  `protobuf:"varint,12,opt,name=createdAt,proto3" json:"createdAt,omitempty"`
	ClosedAt      int64                  `protobuf:"varint,13,opt,name=closedAt,proto3" json:"closedAt,omitempty"`
	Uplink        int64                  `protobuf:"varint,14,opt,name=uplink,proto3" json:"uplink,omitempty"`
	Downlink      int64                  `protobuf:"varint,15,opt,name=downlink,proto3" json:"downlink,omitempty"`
	UplinkTotal   int64                  `protobuf:"varint,16,opt,name=uplinkTotal,proto3" json:"uplinkTotal,omitempty"`
	DownlinkTotal int64                  `protobuf:"varint,17,opt,name=downlinkTotal,proto3" json:"downlinkTotal,omitempty"`
	Rule          string                 `protobuf:"bytes,18,opt,name=rule,proto3" json:"rule,omitempty"`
	Outbound      string                 `protobuf:"bytes,19,opt,name=outbound,proto3" json:"outbound,omitempty"`
	OutboundType  string                 `protobuf:"bytes,20,opt,name=outboundType,proto3" json:"outboundType,omitempty"`
	ChainList     []string               `protobuf:"bytes,21,rep,name=chainList,proto3" json:"chainList,omitempty"`
	ProcessInfo   *ProcessInfo           `protobuf:"bytes,22,opt,name=processInfo,proto3" json:"processInfo,omitempty"`
	// lx: SPEC 017 — transport detour tail of the final outbound (Chain omits it by
	// design). Order: final outbound → outward. Empty for outbounds without a detour.
	DetourList    []string           `protobuf:"bytes,23,rep,name=detourList,proto3" json:"detourList,omitempty"`
	Refused       *ConnectionRefusal `protobuf:"bytes,100,opt,name=refused,proto3" json:"refused,omitempty"` // lx: SPEC 189 — set if a reject rule ended it
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *Connection) Reset() {
	*x = Connection{}
	mi := &file_daemon_started_service_proto_msgTypes[17]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *Connection) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*Connection) ProtoMessage() {}

func (x *Connection) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[17]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use Connection.ProtoReflect.Descriptor instead.
func (*Connection) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{17}
}

func (x *Connection) GetId() string {
	if x != nil {
		return x.Id
	}
	return ""
}

func (x *Connection) GetInbound() string {
	if x != nil {
		return x.Inbound
	}
	return ""
}

func (x *Connection) GetInboundType() string {
	if x != nil {
		return x.InboundType
	}
	return ""
}

func (x *Connection) GetIpVersion() int32 {
	if x != nil {
		return x.IpVersion
	}
	return 0
}

func (x *Connection) GetNetwork() string {
	if x != nil {
		return x.Network
	}
	return ""
}

func (x *Connection) GetSource() string {
	if x != nil {
		return x.Source
	}
	return ""
}

func (x *Connection) GetDestination() string {
	if x != nil {
		return x.Destination
	}
	return ""
}

func (x *Connection) GetDomain() string {
	if x != nil {
		return x.Domain
	}
	return ""
}

func (x *Connection) GetProtocol() string {
	if x != nil {
		return x.Protocol
	}
	return ""
}

func (x *Connection) GetUser() string {
	if x != nil {
		return x.User
	}
	return ""
}

func (x *Connection) GetFromOutbound() string {
	if x != nil {
		return x.FromOutbound
	}
	return ""
}

func (x *Connection) GetCreatedAt() int64 {
	if x != nil {
		return x.CreatedAt
	}
	return 0
}

func (x *Connection) GetClosedAt() int64 {
	if x != nil {
		return x.ClosedAt
	}
	return 0
}

func (x *Connection) GetUplink() int64 {
	if x != nil {
		return x.Uplink
	}
	return 0
}

func (x *Connection) GetDownlink() int64 {
	if x != nil {
		return x.Downlink
	}
	return 0
}

func (x *Connection) GetUplinkTotal() int64 {
	if x != nil {
		return x.UplinkTotal
	}
	return 0
}

func (x *Connection) GetDownlinkTotal() int64 {
	if x != nil {
		return x.DownlinkTotal
	}
	return 0
}

func (x *Connection) GetRule() string {
	if x != nil {
		return x.Rule
	}
	return ""
}

func (x *Connection) GetOutbound() string {
	if x != nil {
		return x.Outbound
	}
	return ""
}

func (x *Connection) GetOutboundType() string {
	if x != nil {
		return x.OutboundType
	}
	return ""
}

func (x *Connection) GetChainList() []string {
	if x != nil {
		return x.ChainList
	}
	return nil
}

func (x *Connection) GetProcessInfo() *ProcessInfo {
	if x != nil {
		return x.ProcessInfo
	}
	return nil
}

func (x *Connection) GetDetourList() []string {
	if x != nil {
		return x.DetourList
	}
	return nil
}

func (x *Connection) GetRefused() *ConnectionRefusal {
	if x != nil {
		return x.Refused
	}
	return nil
}

type ProcessInfo struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	ProcessId     uint32                 `protobuf:"varint,1,opt,name=processId,proto3" json:"processId,omitempty"`
	UserId        int32                  `protobuf:"varint,2,opt,name=userId,proto3" json:"userId,omitempty"`
	UserName      string                 `protobuf:"bytes,3,opt,name=userName,proto3" json:"userName,omitempty"`
	ProcessPath   string                 `protobuf:"bytes,4,opt,name=processPath,proto3" json:"processPath,omitempty"`
	PackageNames  []string               `protobuf:"bytes,5,rep,name=packageNames,proto3" json:"packageNames,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *ProcessInfo) Reset() {
	*x = ProcessInfo{}
	mi := &file_daemon_started_service_proto_msgTypes[18]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ProcessInfo) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ProcessInfo) ProtoMessage() {}

func (x *ProcessInfo) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[18]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use ProcessInfo.ProtoReflect.Descriptor instead.
func (*ProcessInfo) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{18}
}

func (x *ProcessInfo) GetProcessId() uint32 {
	if x != nil {
		return x.ProcessId
	}
	return 0
}

func (x *ProcessInfo) GetUserId() int32 {
	if x != nil {
		return x.UserId
	}
	return 0
}

func (x *ProcessInfo) GetUserName() string {
	if x != nil {
		return x.UserName
	}
	return ""
}

func (x *ProcessInfo) GetProcessPath() string {
	if x != nil {
		return x.ProcessPath
	}
	return ""
}

func (x *ProcessInfo) GetPackageNames() []string {
	if x != nil {
		return x.PackageNames
	}
	return nil
}

type CloseConnectionRequest struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Id            string                 `protobuf:"bytes,1,opt,name=id,proto3" json:"id,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *CloseConnectionRequest) Reset() {
	*x = CloseConnectionRequest{}
	mi := &file_daemon_started_service_proto_msgTypes[19]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *CloseConnectionRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*CloseConnectionRequest) ProtoMessage() {}

func (x *CloseConnectionRequest) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[19]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use CloseConnectionRequest.ProtoReflect.Descriptor instead.
func (*CloseConnectionRequest) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{19}
}

func (x *CloseConnectionRequest) GetId() string {
	if x != nil {
		return x.Id
	}
	return ""
}

type DeprecatedWarnings struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Warnings      []*DeprecatedWarning   `protobuf:"bytes,1,rep,name=warnings,proto3" json:"warnings,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *DeprecatedWarnings) Reset() {
	*x = DeprecatedWarnings{}
	mi := &file_daemon_started_service_proto_msgTypes[20]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *DeprecatedWarnings) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*DeprecatedWarnings) ProtoMessage() {}

func (x *DeprecatedWarnings) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[20]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use DeprecatedWarnings.ProtoReflect.Descriptor instead.
func (*DeprecatedWarnings) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{20}
}

func (x *DeprecatedWarnings) GetWarnings() []*DeprecatedWarning {
	if x != nil {
		return x.Warnings
	}
	return nil
}

type DeprecatedWarning struct {
	state             protoimpl.MessageState `protogen:"open.v1"`
	Message           string                 `protobuf:"bytes,1,opt,name=message,proto3" json:"message,omitempty"`
	Impending         bool                   `protobuf:"varint,2,opt,name=impending,proto3" json:"impending,omitempty"`
	MigrationLink     string                 `protobuf:"bytes,3,opt,name=migrationLink,proto3" json:"migrationLink,omitempty"`
	Description       string                 `protobuf:"bytes,4,opt,name=description,proto3" json:"description,omitempty"`
	DeprecatedVersion string                 `protobuf:"bytes,5,opt,name=deprecatedVersion,proto3" json:"deprecatedVersion,omitempty"`
	ScheduledVersion  string                 `protobuf:"bytes,6,opt,name=scheduledVersion,proto3" json:"scheduledVersion,omitempty"`
	unknownFields     protoimpl.UnknownFields
	sizeCache         protoimpl.SizeCache
}

func (x *DeprecatedWarning) Reset() {
	*x = DeprecatedWarning{}
	mi := &file_daemon_started_service_proto_msgTypes[21]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *DeprecatedWarning) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*DeprecatedWarning) ProtoMessage() {}

func (x *DeprecatedWarning) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[21]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use DeprecatedWarning.ProtoReflect.Descriptor instead.
func (*DeprecatedWarning) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{21}
}

func (x *DeprecatedWarning) GetMessage() string {
	if x != nil {
		return x.Message
	}
	return ""
}

func (x *DeprecatedWarning) GetImpending() bool {
	if x != nil {
		return x.Impending
	}
	return false
}

func (x *DeprecatedWarning) GetMigrationLink() string {
	if x != nil {
		return x.MigrationLink
	}
	return ""
}

func (x *DeprecatedWarning) GetDescription() string {
	if x != nil {
		return x.Description
	}
	return ""
}

func (x *DeprecatedWarning) GetDeprecatedVersion() string {
	if x != nil {
		return x.DeprecatedVersion
	}
	return ""
}

func (x *DeprecatedWarning) GetScheduledVersion() string {
	if x != nil {
		return x.ScheduledVersion
	}
	return ""
}

type StartedAt struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	StartedAt     int64                  `protobuf:"varint,1,opt,name=startedAt,proto3" json:"startedAt,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *StartedAt) Reset() {
	*x = StartedAt{}
	mi := &file_daemon_started_service_proto_msgTypes[22]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *StartedAt) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*StartedAt) ProtoMessage() {}

func (x *StartedAt) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[22]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use StartedAt.ProtoReflect.Descriptor instead.
func (*StartedAt) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{22}
}

func (x *StartedAt) GetStartedAt() int64 {
	if x != nil {
		return x.StartedAt
	}
	return 0
}

type OutboundList struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Outbounds     []*GroupItem           `protobuf:"bytes,1,rep,name=outbounds,proto3" json:"outbounds,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *OutboundList) Reset() {
	*x = OutboundList{}
	mi := &file_daemon_started_service_proto_msgTypes[23]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *OutboundList) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*OutboundList) ProtoMessage() {}

func (x *OutboundList) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[23]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use OutboundList.ProtoReflect.Descriptor instead.
func (*OutboundList) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{23}
}

func (x *OutboundList) GetOutbounds() []*GroupItem {
	if x != nil {
		return x.Outbounds
	}
	return nil
}

type NetworkQualityTestRequest struct {
	state             protoimpl.MessageState `protogen:"open.v1"`
	ConfigURL         string                 `protobuf:"bytes,1,opt,name=configURL,proto3" json:"configURL,omitempty"`
	OutboundTag       string                 `protobuf:"bytes,2,opt,name=outboundTag,proto3" json:"outboundTag,omitempty"`
	Serial            bool                   `protobuf:"varint,3,opt,name=serial,proto3" json:"serial,omitempty"`
	MaxRuntimeSeconds int32                  `protobuf:"varint,4,opt,name=maxRuntimeSeconds,proto3" json:"maxRuntimeSeconds,omitempty"`
	Http3             bool                   `protobuf:"varint,5,opt,name=http3,proto3" json:"http3,omitempty"`
	unknownFields     protoimpl.UnknownFields
	sizeCache         protoimpl.SizeCache
}

func (x *NetworkQualityTestRequest) Reset() {
	*x = NetworkQualityTestRequest{}
	mi := &file_daemon_started_service_proto_msgTypes[24]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *NetworkQualityTestRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*NetworkQualityTestRequest) ProtoMessage() {}

func (x *NetworkQualityTestRequest) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[24]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use NetworkQualityTestRequest.ProtoReflect.Descriptor instead.
func (*NetworkQualityTestRequest) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{24}
}

func (x *NetworkQualityTestRequest) GetConfigURL() string {
	if x != nil {
		return x.ConfigURL
	}
	return ""
}

func (x *NetworkQualityTestRequest) GetOutboundTag() string {
	if x != nil {
		return x.OutboundTag
	}
	return ""
}

func (x *NetworkQualityTestRequest) GetSerial() bool {
	if x != nil {
		return x.Serial
	}
	return false
}

func (x *NetworkQualityTestRequest) GetMaxRuntimeSeconds() int32 {
	if x != nil {
		return x.MaxRuntimeSeconds
	}
	return 0
}

func (x *NetworkQualityTestRequest) GetHttp3() bool {
	if x != nil {
		return x.Http3
	}
	return false
}

type NetworkQualityTestProgress struct {
	state                    protoimpl.MessageState `protogen:"open.v1"`
	Phase                    int32                  `protobuf:"varint,1,opt,name=phase,proto3" json:"phase,omitempty"`
	DownloadCapacity         int64                  `protobuf:"varint,2,opt,name=downloadCapacity,proto3" json:"downloadCapacity,omitempty"`
	UploadCapacity           int64                  `protobuf:"varint,3,opt,name=uploadCapacity,proto3" json:"uploadCapacity,omitempty"`
	DownloadRPM              int32                  `protobuf:"varint,4,opt,name=downloadRPM,proto3" json:"downloadRPM,omitempty"`
	UploadRPM                int32                  `protobuf:"varint,5,opt,name=uploadRPM,proto3" json:"uploadRPM,omitempty"`
	IdleLatencyMs            int32                  `protobuf:"varint,6,opt,name=idleLatencyMs,proto3" json:"idleLatencyMs,omitempty"`
	ElapsedMs                int64                  `protobuf:"varint,7,opt,name=elapsedMs,proto3" json:"elapsedMs,omitempty"`
	IsFinal                  bool                   `protobuf:"varint,8,opt,name=isFinal,proto3" json:"isFinal,omitempty"`
	Error                    string                 `protobuf:"bytes,9,opt,name=error,proto3" json:"error,omitempty"`
	DownloadCapacityAccuracy int32                  `protobuf:"varint,10,opt,name=downloadCapacityAccuracy,proto3" json:"downloadCapacityAccuracy,omitempty"`
	UploadCapacityAccuracy   int32                  `protobuf:"varint,11,opt,name=uploadCapacityAccuracy,proto3" json:"uploadCapacityAccuracy,omitempty"`
	DownloadRPMAccuracy      int32                  `protobuf:"varint,12,opt,name=downloadRPMAccuracy,proto3" json:"downloadRPMAccuracy,omitempty"`
	UploadRPMAccuracy        int32                  `protobuf:"varint,13,opt,name=uploadRPMAccuracy,proto3" json:"uploadRPMAccuracy,omitempty"`
	unknownFields            protoimpl.UnknownFields
	sizeCache                protoimpl.SizeCache
}

func (x *NetworkQualityTestProgress) Reset() {
	*x = NetworkQualityTestProgress{}
	mi := &file_daemon_started_service_proto_msgTypes[25]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *NetworkQualityTestProgress) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*NetworkQualityTestProgress) ProtoMessage() {}

func (x *NetworkQualityTestProgress) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[25]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use NetworkQualityTestProgress.ProtoReflect.Descriptor instead.
func (*NetworkQualityTestProgress) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{25}
}

func (x *NetworkQualityTestProgress) GetPhase() int32 {
	if x != nil {
		return x.Phase
	}
	return 0
}

func (x *NetworkQualityTestProgress) GetDownloadCapacity() int64 {
	if x != nil {
		return x.DownloadCapacity
	}
	return 0
}

func (x *NetworkQualityTestProgress) GetUploadCapacity() int64 {
	if x != nil {
		return x.UploadCapacity
	}
	return 0
}

func (x *NetworkQualityTestProgress) GetDownloadRPM() int32 {
	if x != nil {
		return x.DownloadRPM
	}
	return 0
}

func (x *NetworkQualityTestProgress) GetUploadRPM() int32 {
	if x != nil {
		return x.UploadRPM
	}
	return 0
}

func (x *NetworkQualityTestProgress) GetIdleLatencyMs() int32 {
	if x != nil {
		return x.IdleLatencyMs
	}
	return 0
}

func (x *NetworkQualityTestProgress) GetElapsedMs() int64 {
	if x != nil {
		return x.ElapsedMs
	}
	return 0
}

func (x *NetworkQualityTestProgress) GetIsFinal() bool {
	if x != nil {
		return x.IsFinal
	}
	return false
}

func (x *NetworkQualityTestProgress) GetError() string {
	if x != nil {
		return x.Error
	}
	return ""
}

func (x *NetworkQualityTestProgress) GetDownloadCapacityAccuracy() int32 {
	if x != nil {
		return x.DownloadCapacityAccuracy
	}
	return 0
}

func (x *NetworkQualityTestProgress) GetUploadCapacityAccuracy() int32 {
	if x != nil {
		return x.UploadCapacityAccuracy
	}
	return 0
}

func (x *NetworkQualityTestProgress) GetDownloadRPMAccuracy() int32 {
	if x != nil {
		return x.DownloadRPMAccuracy
	}
	return 0
}

func (x *NetworkQualityTestProgress) GetUploadRPMAccuracy() int32 {
	if x != nil {
		return x.UploadRPMAccuracy
	}
	return 0
}

type STUNTestRequest struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Server        string                 `protobuf:"bytes,1,opt,name=server,proto3" json:"server,omitempty"`
	OutboundTag   string                 `protobuf:"bytes,2,opt,name=outboundTag,proto3" json:"outboundTag,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *STUNTestRequest) Reset() {
	*x = STUNTestRequest{}
	mi := &file_daemon_started_service_proto_msgTypes[26]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *STUNTestRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*STUNTestRequest) ProtoMessage() {}

func (x *STUNTestRequest) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[26]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use STUNTestRequest.ProtoReflect.Descriptor instead.
func (*STUNTestRequest) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{26}
}

func (x *STUNTestRequest) GetServer() string {
	if x != nil {
		return x.Server
	}
	return ""
}

func (x *STUNTestRequest) GetOutboundTag() string {
	if x != nil {
		return x.OutboundTag
	}
	return ""
}

type STUNTestProgress struct {
	state            protoimpl.MessageState `protogen:"open.v1"`
	Phase            int32                  `protobuf:"varint,1,opt,name=phase,proto3" json:"phase,omitempty"`
	ExternalAddr     string                 `protobuf:"bytes,2,opt,name=externalAddr,proto3" json:"externalAddr,omitempty"`
	LatencyMs        int32                  `protobuf:"varint,3,opt,name=latencyMs,proto3" json:"latencyMs,omitempty"`
	NatMapping       int32                  `protobuf:"varint,4,opt,name=natMapping,proto3" json:"natMapping,omitempty"`
	NatFiltering     int32                  `protobuf:"varint,5,opt,name=natFiltering,proto3" json:"natFiltering,omitempty"`
	IsFinal          bool                   `protobuf:"varint,6,opt,name=isFinal,proto3" json:"isFinal,omitempty"`
	Error            string                 `protobuf:"bytes,7,opt,name=error,proto3" json:"error,omitempty"`
	NatTypeSupported bool                   `protobuf:"varint,8,opt,name=natTypeSupported,proto3" json:"natTypeSupported,omitempty"`
	// STUN test through the router (SPEC 139 §3.5): an empty outboundTag routes
	// the test as an ordinary UDP connection and streams the connection-test
	// stages. A message with stage set repeats the last progress fields.
	Stage           *ConnectionTestStage `protobuf:"bytes,100,opt,name=stage,proto3" json:"stage,omitempty"`                      // a stage of the routed test (new or completed — same id)
	Routed          bool                 `protobuf:"varint,101,opt,name=routed,proto3" json:"routed,omitempty"`                   // the test went through the router
	RootCause       uint32               `protobuf:"varint,102,opt,name=rootCause,proto3" json:"rootCause,omitempty"`             // final message: stage id; 0 — the path was completed
	StagesTruncated bool                 `protobuf:"varint,103,opt,name=stagesTruncated,proto3" json:"stagesTruncated,omitempty"` // final message: the stage cap was hit
	unknownFields   protoimpl.UnknownFields
	sizeCache       protoimpl.SizeCache
}

func (x *STUNTestProgress) Reset() {
	*x = STUNTestProgress{}
	mi := &file_daemon_started_service_proto_msgTypes[27]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *STUNTestProgress) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*STUNTestProgress) ProtoMessage() {}

func (x *STUNTestProgress) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[27]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use STUNTestProgress.ProtoReflect.Descriptor instead.
func (*STUNTestProgress) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{27}
}

func (x *STUNTestProgress) GetPhase() int32 {
	if x != nil {
		return x.Phase
	}
	return 0
}

func (x *STUNTestProgress) GetExternalAddr() string {
	if x != nil {
		return x.ExternalAddr
	}
	return ""
}

func (x *STUNTestProgress) GetLatencyMs() int32 {
	if x != nil {
		return x.LatencyMs
	}
	return 0
}

func (x *STUNTestProgress) GetNatMapping() int32 {
	if x != nil {
		return x.NatMapping
	}
	return 0
}

func (x *STUNTestProgress) GetNatFiltering() int32 {
	if x != nil {
		return x.NatFiltering
	}
	return 0
}

func (x *STUNTestProgress) GetIsFinal() bool {
	if x != nil {
		return x.IsFinal
	}
	return false
}

func (x *STUNTestProgress) GetError() string {
	if x != nil {
		return x.Error
	}
	return ""
}

func (x *STUNTestProgress) GetNatTypeSupported() bool {
	if x != nil {
		return x.NatTypeSupported
	}
	return false
}

func (x *STUNTestProgress) GetStage() *ConnectionTestStage {
	if x != nil {
		return x.Stage
	}
	return nil
}

func (x *STUNTestProgress) GetRouted() bool {
	if x != nil {
		return x.Routed
	}
	return false
}

func (x *STUNTestProgress) GetRootCause() uint32 {
	if x != nil {
		return x.RootCause
	}
	return 0
}

func (x *STUNTestProgress) GetStagesTruncated() bool {
	if x != nil {
		return x.StagesTruncated
	}
	return false
}

type TailscaleStatusUpdate struct {
	state         protoimpl.MessageState     `protogen:"open.v1"`
	Endpoints     []*TailscaleEndpointStatus `protobuf:"bytes,1,rep,name=endpoints,proto3" json:"endpoints,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *TailscaleStatusUpdate) Reset() {
	*x = TailscaleStatusUpdate{}
	mi := &file_daemon_started_service_proto_msgTypes[28]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *TailscaleStatusUpdate) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*TailscaleStatusUpdate) ProtoMessage() {}

func (x *TailscaleStatusUpdate) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[28]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use TailscaleStatusUpdate.ProtoReflect.Descriptor instead.
func (*TailscaleStatusUpdate) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{28}
}

func (x *TailscaleStatusUpdate) GetEndpoints() []*TailscaleEndpointStatus {
	if x != nil {
		return x.Endpoints
	}
	return nil
}

type TailscaleEndpointStatus struct {
	state              protoimpl.MessageState `protogen:"open.v1"`
	EndpointTag        string                 `protobuf:"bytes,1,opt,name=endpointTag,proto3" json:"endpointTag,omitempty"`
	BackendState       string                 `protobuf:"bytes,2,opt,name=backendState,proto3" json:"backendState,omitempty"`
	StateText          string                 `protobuf:"bytes,3,opt,name=stateText,proto3" json:"stateText,omitempty"`
	AuthURL            string                 `protobuf:"bytes,4,opt,name=authURL,proto3" json:"authURL,omitempty"`
	NetworkName        string                 `protobuf:"bytes,5,opt,name=networkName,proto3" json:"networkName,omitempty"`
	MagicDNSSuffix     string                 `protobuf:"bytes,6,opt,name=magicDNSSuffix,proto3" json:"magicDNSSuffix,omitempty"`
	Self               *TailscalePeer         `protobuf:"bytes,7,opt,name=self,proto3" json:"self,omitempty"`
	UserGroups         []*TailscaleUserGroup  `protobuf:"bytes,8,rep,name=userGroups,proto3" json:"userGroups,omitempty"`
	ExitNode           *TailscalePeer         `protobuf:"bytes,9,opt,name=exitNode,proto3" json:"exitNode,omitempty"`
	KeyAuth            bool                   `protobuf:"varint,10,opt,name=keyAuth,proto3" json:"keyAuth,omitempty"`
	CanShareFiles      bool                   `protobuf:"varint,11,opt,name=canShareFiles,proto3" json:"canShareFiles,omitempty"`
	WaitingFileCount   int32                  `protobuf:"varint,12,opt,name=waitingFileCount,proto3" json:"waitingFileCount,omitempty"`
	ReceivingFileCount int32                  `protobuf:"varint,13,opt,name=receivingFileCount,proto3" json:"receivingFileCount,omitempty"`
	UnreadFileCount    int32                  `protobuf:"varint,14,opt,name=unreadFileCount,proto3" json:"unreadFileCount,omitempty"`
	CertDomains        []string               `protobuf:"bytes,15,rep,name=certDomains,proto3" json:"certDomains,omitempty"`
	// lx:begin lx_command
	// Health warnings from the Tailscale backend (no DERP connection, exit node
	// offline, ...); empty when healthy. lx: SPEC 115.
	Health        []string `protobuf:"bytes,16,rep,name=health,proto3" json:"health,omitempty"` // lx:end lx_command
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *TailscaleEndpointStatus) Reset() {
	*x = TailscaleEndpointStatus{}
	mi := &file_daemon_started_service_proto_msgTypes[29]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *TailscaleEndpointStatus) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*TailscaleEndpointStatus) ProtoMessage() {}

func (x *TailscaleEndpointStatus) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[29]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use TailscaleEndpointStatus.ProtoReflect.Descriptor instead.
func (*TailscaleEndpointStatus) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{29}
}

func (x *TailscaleEndpointStatus) GetEndpointTag() string {
	if x != nil {
		return x.EndpointTag
	}
	return ""
}

func (x *TailscaleEndpointStatus) GetBackendState() string {
	if x != nil {
		return x.BackendState
	}
	return ""
}

func (x *TailscaleEndpointStatus) GetStateText() string {
	if x != nil {
		return x.StateText
	}
	return ""
}

func (x *TailscaleEndpointStatus) GetAuthURL() string {
	if x != nil {
		return x.AuthURL
	}
	return ""
}

func (x *TailscaleEndpointStatus) GetNetworkName() string {
	if x != nil {
		return x.NetworkName
	}
	return ""
}

func (x *TailscaleEndpointStatus) GetMagicDNSSuffix() string {
	if x != nil {
		return x.MagicDNSSuffix
	}
	return ""
}

func (x *TailscaleEndpointStatus) GetSelf() *TailscalePeer {
	if x != nil {
		return x.Self
	}
	return nil
}

func (x *TailscaleEndpointStatus) GetUserGroups() []*TailscaleUserGroup {
	if x != nil {
		return x.UserGroups
	}
	return nil
}

func (x *TailscaleEndpointStatus) GetExitNode() *TailscalePeer {
	if x != nil {
		return x.ExitNode
	}
	return nil
}

func (x *TailscaleEndpointStatus) GetKeyAuth() bool {
	if x != nil {
		return x.KeyAuth
	}
	return false
}

func (x *TailscaleEndpointStatus) GetCanShareFiles() bool {
	if x != nil {
		return x.CanShareFiles
	}
	return false
}

func (x *TailscaleEndpointStatus) GetWaitingFileCount() int32 {
	if x != nil {
		return x.WaitingFileCount
	}
	return 0
}

func (x *TailscaleEndpointStatus) GetReceivingFileCount() int32 {
	if x != nil {
		return x.ReceivingFileCount
	}
	return 0
}

func (x *TailscaleEndpointStatus) GetUnreadFileCount() int32 {
	if x != nil {
		return x.UnreadFileCount
	}
	return 0
}

func (x *TailscaleEndpointStatus) GetCertDomains() []string {
	if x != nil {
		return x.CertDomains
	}
	return nil
}

func (x *TailscaleEndpointStatus) GetHealth() []string {
	if x != nil {
		return x.Health
	}
	return nil
}

type TailscaleUserGroup struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	UserID        int64                  `protobuf:"varint,1,opt,name=userID,proto3" json:"userID,omitempty"`
	LoginName     string                 `protobuf:"bytes,2,opt,name=loginName,proto3" json:"loginName,omitempty"`
	DisplayName   string                 `protobuf:"bytes,3,opt,name=displayName,proto3" json:"displayName,omitempty"`
	ProfilePicURL string                 `protobuf:"bytes,4,opt,name=profilePicURL,proto3" json:"profilePicURL,omitempty"`
	Peers         []*TailscalePeer       `protobuf:"bytes,5,rep,name=peers,proto3" json:"peers,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *TailscaleUserGroup) Reset() {
	*x = TailscaleUserGroup{}
	mi := &file_daemon_started_service_proto_msgTypes[30]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *TailscaleUserGroup) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*TailscaleUserGroup) ProtoMessage() {}

func (x *TailscaleUserGroup) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[30]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use TailscaleUserGroup.ProtoReflect.Descriptor instead.
func (*TailscaleUserGroup) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{30}
}

func (x *TailscaleUserGroup) GetUserID() int64 {
	if x != nil {
		return x.UserID
	}
	return 0
}

func (x *TailscaleUserGroup) GetLoginName() string {
	if x != nil {
		return x.LoginName
	}
	return ""
}

func (x *TailscaleUserGroup) GetDisplayName() string {
	if x != nil {
		return x.DisplayName
	}
	return ""
}

func (x *TailscaleUserGroup) GetProfilePicURL() string {
	if x != nil {
		return x.ProfilePicURL
	}
	return ""
}

func (x *TailscaleUserGroup) GetPeers() []*TailscalePeer {
	if x != nil {
		return x.Peers
	}
	return nil
}

type TailscalePeer struct {
	state           protoimpl.MessageState `protogen:"open.v1"`
	HostName        string                 `protobuf:"bytes,1,opt,name=hostName,proto3" json:"hostName,omitempty"`
	DnsName         string                 `protobuf:"bytes,2,opt,name=dnsName,proto3" json:"dnsName,omitempty"`
	Os              string                 `protobuf:"bytes,3,opt,name=os,proto3" json:"os,omitempty"`
	TailscaleIPs    []string               `protobuf:"bytes,4,rep,name=tailscaleIPs,proto3" json:"tailscaleIPs,omitempty"`
	Online          bool                   `protobuf:"varint,5,opt,name=online,proto3" json:"online,omitempty"`
	ExitNode        bool                   `protobuf:"varint,6,opt,name=exitNode,proto3" json:"exitNode,omitempty"`
	ExitNodeOption  bool                   `protobuf:"varint,7,opt,name=exitNodeOption,proto3" json:"exitNodeOption,omitempty"`
	Active          bool                   `protobuf:"varint,8,opt,name=active,proto3" json:"active,omitempty"`
	RxBytes         int64                  `protobuf:"varint,9,opt,name=rxBytes,proto3" json:"rxBytes,omitempty"`
	TxBytes         int64                  `protobuf:"varint,10,opt,name=txBytes,proto3" json:"txBytes,omitempty"`
	KeyExpiry       int64                  `protobuf:"varint,11,opt,name=keyExpiry,proto3" json:"keyExpiry,omitempty"`
	StableID        string                 `protobuf:"bytes,12,opt,name=stableID,proto3" json:"stableID,omitempty"`
	Expired         bool                   `protobuf:"varint,13,opt,name=expired,proto3" json:"expired,omitempty"`
	SshHostKeys     []string               `protobuf:"bytes,14,rep,name=sshHostKeys,proto3" json:"sshHostKeys,omitempty"`
	ShareeNode      bool                   `protobuf:"varint,15,opt,name=shareeNode,proto3" json:"shareeNode,omitempty"`
	LastSeen        int64                  `protobuf:"varint,16,opt,name=lastSeen,proto3" json:"lastSeen,omitempty"`
	CanReceiveFiles bool                   `protobuf:"varint,17,opt,name=canReceiveFiles,proto3" json:"canReceiveFiles,omitempty"`
	// lx:begin lx_command
	// Path to the peer as magicsock would send right now (SPEC 115). The verdict
	// is the core's: endpoint set → DIRECT; else peerRelay set → PEER_RELAY; else
	// the node has ever sent to the peer → DERP; else NONE. Fresh on every
	// GetTailscaleStatus; in SubscribeTailscaleStatus it is the snapshot taken at
	// the last event. Field names match TailscalePingResponse.
	Path           TailscalePeerPath `protobuf:"varint,18,opt,name=path,proto3,enum=daemon.TailscalePeerPath" json:"path,omitempty"`
	Endpoint       string            `protobuf:"bytes,19,opt,name=endpoint,proto3" json:"endpoint,omitempty"`             // ip:port of the direct UDP path; empty otherwise
	PeerRelay      string            `protobuf:"bytes,20,opt,name=peerRelay,proto3" json:"peerRelay,omitempty"`           // ip:port:vni of the peer relay; empty otherwise
	DerpRegionCode string            `protobuf:"bytes,21,opt,name=derpRegionCode,proto3" json:"derpRegionCode,omitempty"` // peer's home DERP region; also set when direct; empty until known
	LastHandshake  int64             `protobuf:"varint,22,opt,name=lastHandshake,proto3" json:"lastHandshake,omitempty"`  // Unix seconds of the last WireGuard handshake; 0 = none yet
	unknownFields  protoimpl.UnknownFields
	sizeCache      protoimpl.SizeCache
}

func (x *TailscalePeer) Reset() {
	*x = TailscalePeer{}
	mi := &file_daemon_started_service_proto_msgTypes[31]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *TailscalePeer) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*TailscalePeer) ProtoMessage() {}

func (x *TailscalePeer) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[31]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use TailscalePeer.ProtoReflect.Descriptor instead.
func (*TailscalePeer) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{31}
}

func (x *TailscalePeer) GetHostName() string {
	if x != nil {
		return x.HostName
	}
	return ""
}

func (x *TailscalePeer) GetDnsName() string {
	if x != nil {
		return x.DnsName
	}
	return ""
}

func (x *TailscalePeer) GetOs() string {
	if x != nil {
		return x.Os
	}
	return ""
}

func (x *TailscalePeer) GetTailscaleIPs() []string {
	if x != nil {
		return x.TailscaleIPs
	}
	return nil
}

func (x *TailscalePeer) GetOnline() bool {
	if x != nil {
		return x.Online
	}
	return false
}

func (x *TailscalePeer) GetExitNode() bool {
	if x != nil {
		return x.ExitNode
	}
	return false
}

func (x *TailscalePeer) GetExitNodeOption() bool {
	if x != nil {
		return x.ExitNodeOption
	}
	return false
}

func (x *TailscalePeer) GetActive() bool {
	if x != nil {
		return x.Active
	}
	return false
}

func (x *TailscalePeer) GetRxBytes() int64 {
	if x != nil {
		return x.RxBytes
	}
	return 0
}

func (x *TailscalePeer) GetTxBytes() int64 {
	if x != nil {
		return x.TxBytes
	}
	return 0
}

func (x *TailscalePeer) GetKeyExpiry() int64 {
	if x != nil {
		return x.KeyExpiry
	}
	return 0
}

func (x *TailscalePeer) GetStableID() string {
	if x != nil {
		return x.StableID
	}
	return ""
}

func (x *TailscalePeer) GetExpired() bool {
	if x != nil {
		return x.Expired
	}
	return false
}

func (x *TailscalePeer) GetSshHostKeys() []string {
	if x != nil {
		return x.SshHostKeys
	}
	return nil
}

func (x *TailscalePeer) GetShareeNode() bool {
	if x != nil {
		return x.ShareeNode
	}
	return false
}

func (x *TailscalePeer) GetLastSeen() int64 {
	if x != nil {
		return x.LastSeen
	}
	return 0
}

func (x *TailscalePeer) GetCanReceiveFiles() bool {
	if x != nil {
		return x.CanReceiveFiles
	}
	return false
}

func (x *TailscalePeer) GetPath() TailscalePeerPath {
	if x != nil {
		return x.Path
	}
	return TailscalePeerPath_TAILSCALE_PEER_PATH_NONE
}

func (x *TailscalePeer) GetEndpoint() string {
	if x != nil {
		return x.Endpoint
	}
	return ""
}

func (x *TailscalePeer) GetPeerRelay() string {
	if x != nil {
		return x.PeerRelay
	}
	return ""
}

func (x *TailscalePeer) GetDerpRegionCode() string {
	if x != nil {
		return x.DerpRegionCode
	}
	return ""
}

func (x *TailscalePeer) GetLastHandshake() int64 {
	if x != nil {
		return x.LastHandshake
	}
	return 0
}

type TailscalePingRequest struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	EndpointTag   string                 `protobuf:"bytes,1,opt,name=endpointTag,proto3" json:"endpointTag,omitempty"`
	PeerIP        string                 `protobuf:"bytes,2,opt,name=peerIP,proto3" json:"peerIP,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *TailscalePingRequest) Reset() {
	*x = TailscalePingRequest{}
	mi := &file_daemon_started_service_proto_msgTypes[32]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *TailscalePingRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*TailscalePingRequest) ProtoMessage() {}

func (x *TailscalePingRequest) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[32]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use TailscalePingRequest.ProtoReflect.Descriptor instead.
func (*TailscalePingRequest) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{32}
}

func (x *TailscalePingRequest) GetEndpointTag() string {
	if x != nil {
		return x.EndpointTag
	}
	return ""
}

func (x *TailscalePingRequest) GetPeerIP() string {
	if x != nil {
		return x.PeerIP
	}
	return ""
}

type TailscalePingResponse struct {
	state          protoimpl.MessageState `protogen:"open.v1"`
	LatencyMs      float64                `protobuf:"fixed64,1,opt,name=latencyMs,proto3" json:"latencyMs,omitempty"`
	IsDirect       bool                   `protobuf:"varint,2,opt,name=isDirect,proto3" json:"isDirect,omitempty"`
	Endpoint       string                 `protobuf:"bytes,3,opt,name=endpoint,proto3" json:"endpoint,omitempty"`
	DerpRegionID   int32                  `protobuf:"varint,4,opt,name=derpRegionID,proto3" json:"derpRegionID,omitempty"`
	DerpRegionCode string                 `protobuf:"bytes,5,opt,name=derpRegionCode,proto3" json:"derpRegionCode,omitempty"`
	Error          string                 `protobuf:"bytes,6,opt,name=error,proto3" json:"error,omitempty"`
	PeerRelay      string                 `protobuf:"bytes,7,opt,name=peerRelay,proto3" json:"peerRelay,omitempty"`
	unknownFields  protoimpl.UnknownFields
	sizeCache      protoimpl.SizeCache
}

func (x *TailscalePingResponse) Reset() {
	*x = TailscalePingResponse{}
	mi := &file_daemon_started_service_proto_msgTypes[33]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *TailscalePingResponse) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*TailscalePingResponse) ProtoMessage() {}

func (x *TailscalePingResponse) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[33]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use TailscalePingResponse.ProtoReflect.Descriptor instead.
func (*TailscalePingResponse) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{33}
}

func (x *TailscalePingResponse) GetLatencyMs() float64 {
	if x != nil {
		return x.LatencyMs
	}
	return 0
}

func (x *TailscalePingResponse) GetIsDirect() bool {
	if x != nil {
		return x.IsDirect
	}
	return false
}

func (x *TailscalePingResponse) GetEndpoint() string {
	if x != nil {
		return x.Endpoint
	}
	return ""
}

func (x *TailscalePingResponse) GetDerpRegionID() int32 {
	if x != nil {
		return x.DerpRegionID
	}
	return 0
}

func (x *TailscalePingResponse) GetDerpRegionCode() string {
	if x != nil {
		return x.DerpRegionCode
	}
	return ""
}

func (x *TailscalePingResponse) GetError() string {
	if x != nil {
		return x.Error
	}
	return ""
}

func (x *TailscalePingResponse) GetPeerRelay() string {
	if x != nil {
		return x.PeerRelay
	}
	return ""
}

type SetTailscaleExitNodeRequest struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	EndpointTag   string                 `protobuf:"bytes,1,opt,name=endpointTag,proto3" json:"endpointTag,omitempty"`
	StableID      string                 `protobuf:"bytes,2,opt,name=stableID,proto3" json:"stableID,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *SetTailscaleExitNodeRequest) Reset() {
	*x = SetTailscaleExitNodeRequest{}
	mi := &file_daemon_started_service_proto_msgTypes[34]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *SetTailscaleExitNodeRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*SetTailscaleExitNodeRequest) ProtoMessage() {}

func (x *SetTailscaleExitNodeRequest) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[34]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use SetTailscaleExitNodeRequest.ProtoReflect.Descriptor instead.
func (*SetTailscaleExitNodeRequest) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{34}
}

func (x *SetTailscaleExitNodeRequest) GetEndpointTag() string {
	if x != nil {
		return x.EndpointTag
	}
	return ""
}

func (x *SetTailscaleExitNodeRequest) GetStableID() string {
	if x != nil {
		return x.StableID
	}
	return ""
}

type TailscaleLogoutRequest struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	EndpointTag   string                 `protobuf:"bytes,1,opt,name=endpointTag,proto3" json:"endpointTag,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *TailscaleLogoutRequest) Reset() {
	*x = TailscaleLogoutRequest{}
	mi := &file_daemon_started_service_proto_msgTypes[35]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *TailscaleLogoutRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*TailscaleLogoutRequest) ProtoMessage() {}

func (x *TailscaleLogoutRequest) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[35]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use TailscaleLogoutRequest.ProtoReflect.Descriptor instead.
func (*TailscaleLogoutRequest) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{35}
}

func (x *TailscaleLogoutRequest) GetEndpointTag() string {
	if x != nil {
		return x.EndpointTag
	}
	return ""
}

type TailscaleReauthenticateRequest struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	EndpointTag   string                 `protobuf:"bytes,1,opt,name=endpointTag,proto3" json:"endpointTag,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *TailscaleReauthenticateRequest) Reset() {
	*x = TailscaleReauthenticateRequest{}
	mi := &file_daemon_started_service_proto_msgTypes[36]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *TailscaleReauthenticateRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*TailscaleReauthenticateRequest) ProtoMessage() {}

func (x *TailscaleReauthenticateRequest) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[36]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use TailscaleReauthenticateRequest.ProtoReflect.Descriptor instead.
func (*TailscaleReauthenticateRequest) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{36}
}

func (x *TailscaleReauthenticateRequest) GetEndpointTag() string {
	if x != nil {
		return x.EndpointTag
	}
	return ""
}

type TailscaleCertificateRequest struct {
	state              protoimpl.MessageState `protogen:"open.v1"`
	EndpointTag        string                 `protobuf:"bytes,1,opt,name=endpointTag,proto3" json:"endpointTag,omitempty"`
	Domain             string                 `protobuf:"bytes,2,opt,name=domain,proto3" json:"domain,omitempty"`
	MinValiditySeconds int64                  `protobuf:"varint,3,opt,name=minValiditySeconds,proto3" json:"minValiditySeconds,omitempty"`
	unknownFields      protoimpl.UnknownFields
	sizeCache          protoimpl.SizeCache
}

func (x *TailscaleCertificateRequest) Reset() {
	*x = TailscaleCertificateRequest{}
	mi := &file_daemon_started_service_proto_msgTypes[37]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *TailscaleCertificateRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*TailscaleCertificateRequest) ProtoMessage() {}

func (x *TailscaleCertificateRequest) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[37]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use TailscaleCertificateRequest.ProtoReflect.Descriptor instead.
func (*TailscaleCertificateRequest) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{37}
}

func (x *TailscaleCertificateRequest) GetEndpointTag() string {
	if x != nil {
		return x.EndpointTag
	}
	return ""
}

func (x *TailscaleCertificateRequest) GetDomain() string {
	if x != nil {
		return x.Domain
	}
	return ""
}

func (x *TailscaleCertificateRequest) GetMinValiditySeconds() int64 {
	if x != nil {
		return x.MinValiditySeconds
	}
	return 0
}

type TailscaleCertificate struct {
	state          protoimpl.MessageState `protogen:"open.v1"`
	CertificatePEM []byte                 `protobuf:"bytes,1,opt,name=certificatePEM,proto3" json:"certificatePEM,omitempty"`
	PrivateKeyPEM  []byte                 `protobuf:"bytes,2,opt,name=privateKeyPEM,proto3" json:"privateKeyPEM,omitempty"`
	unknownFields  protoimpl.UnknownFields
	sizeCache      protoimpl.SizeCache
}

func (x *TailscaleCertificate) Reset() {
	*x = TailscaleCertificate{}
	mi := &file_daemon_started_service_proto_msgTypes[38]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *TailscaleCertificate) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*TailscaleCertificate) ProtoMessage() {}

func (x *TailscaleCertificate) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[38]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use TailscaleCertificate.ProtoReflect.Descriptor instead.
func (*TailscaleCertificate) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{38}
}

func (x *TailscaleCertificate) GetCertificatePEM() []byte {
	if x != nil {
		return x.CertificatePEM
	}
	return nil
}

func (x *TailscaleCertificate) GetPrivateKeyPEM() []byte {
	if x != nil {
		return x.PrivateKeyPEM
	}
	return nil
}

type TailscaleSSHClientMessage struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// Types that are valid to be assigned to Message:
	//
	//	*TailscaleSSHClientMessage_Start
	//	*TailscaleSSHClientMessage_Input
	//	*TailscaleSSHClientMessage_Resize
	Message       isTailscaleSSHClientMessage_Message `protobuf_oneof:"message"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *TailscaleSSHClientMessage) Reset() {
	*x = TailscaleSSHClientMessage{}
	mi := &file_daemon_started_service_proto_msgTypes[39]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *TailscaleSSHClientMessage) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*TailscaleSSHClientMessage) ProtoMessage() {}

func (x *TailscaleSSHClientMessage) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[39]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use TailscaleSSHClientMessage.ProtoReflect.Descriptor instead.
func (*TailscaleSSHClientMessage) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{39}
}

func (x *TailscaleSSHClientMessage) GetMessage() isTailscaleSSHClientMessage_Message {
	if x != nil {
		return x.Message
	}
	return nil
}

func (x *TailscaleSSHClientMessage) GetStart() *TailscaleSSHStart {
	if x != nil {
		if x, ok := x.Message.(*TailscaleSSHClientMessage_Start); ok {
			return x.Start
		}
	}
	return nil
}

func (x *TailscaleSSHClientMessage) GetInput() *TailscaleSSHInput {
	if x != nil {
		if x, ok := x.Message.(*TailscaleSSHClientMessage_Input); ok {
			return x.Input
		}
	}
	return nil
}

func (x *TailscaleSSHClientMessage) GetResize() *TailscaleSSHResize {
	if x != nil {
		if x, ok := x.Message.(*TailscaleSSHClientMessage_Resize); ok {
			return x.Resize
		}
	}
	return nil
}

type isTailscaleSSHClientMessage_Message interface {
	isTailscaleSSHClientMessage_Message()
}

type TailscaleSSHClientMessage_Start struct {
	Start *TailscaleSSHStart `protobuf:"bytes,1,opt,name=start,proto3,oneof"`
}

type TailscaleSSHClientMessage_Input struct {
	Input *TailscaleSSHInput `protobuf:"bytes,2,opt,name=input,proto3,oneof"`
}

type TailscaleSSHClientMessage_Resize struct {
	Resize *TailscaleSSHResize `protobuf:"bytes,3,opt,name=resize,proto3,oneof"`
}

func (*TailscaleSSHClientMessage_Start) isTailscaleSSHClientMessage_Message() {}

func (*TailscaleSSHClientMessage_Input) isTailscaleSSHClientMessage_Message() {}

func (*TailscaleSSHClientMessage_Resize) isTailscaleSSHClientMessage_Message() {}

type TailscaleSSHStart struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	EndpointTag   string                 `protobuf:"bytes,1,opt,name=endpointTag,proto3" json:"endpointTag,omitempty"`
	PeerAddress   string                 `protobuf:"bytes,2,opt,name=peerAddress,proto3" json:"peerAddress,omitempty"`
	Username      string                 `protobuf:"bytes,3,opt,name=username,proto3" json:"username,omitempty"`
	TerminalType  string                 `protobuf:"bytes,4,opt,name=terminalType,proto3" json:"terminalType,omitempty"`
	Columns       int32                  `protobuf:"varint,5,opt,name=columns,proto3" json:"columns,omitempty"`
	Rows          int32                  `protobuf:"varint,6,opt,name=rows,proto3" json:"rows,omitempty"`
	WidthPixels   int32                  `protobuf:"varint,7,opt,name=widthPixels,proto3" json:"widthPixels,omitempty"`
	HeightPixels  int32                  `protobuf:"varint,8,opt,name=heightPixels,proto3" json:"heightPixels,omitempty"`
	HostKeys      []string               `protobuf:"bytes,9,rep,name=hostKeys,proto3" json:"hostKeys,omitempty"`
	ForwardAgent  bool                   `protobuf:"varint,10,opt,name=forward_agent,json=forwardAgent,proto3" json:"forward_agent,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *TailscaleSSHStart) Reset() {
	*x = TailscaleSSHStart{}
	mi := &file_daemon_started_service_proto_msgTypes[40]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *TailscaleSSHStart) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*TailscaleSSHStart) ProtoMessage() {}

func (x *TailscaleSSHStart) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[40]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use TailscaleSSHStart.ProtoReflect.Descriptor instead.
func (*TailscaleSSHStart) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{40}
}

func (x *TailscaleSSHStart) GetEndpointTag() string {
	if x != nil {
		return x.EndpointTag
	}
	return ""
}

func (x *TailscaleSSHStart) GetPeerAddress() string {
	if x != nil {
		return x.PeerAddress
	}
	return ""
}

func (x *TailscaleSSHStart) GetUsername() string {
	if x != nil {
		return x.Username
	}
	return ""
}

func (x *TailscaleSSHStart) GetTerminalType() string {
	if x != nil {
		return x.TerminalType
	}
	return ""
}

func (x *TailscaleSSHStart) GetColumns() int32 {
	if x != nil {
		return x.Columns
	}
	return 0
}

func (x *TailscaleSSHStart) GetRows() int32 {
	if x != nil {
		return x.Rows
	}
	return 0
}

func (x *TailscaleSSHStart) GetWidthPixels() int32 {
	if x != nil {
		return x.WidthPixels
	}
	return 0
}

func (x *TailscaleSSHStart) GetHeightPixels() int32 {
	if x != nil {
		return x.HeightPixels
	}
	return 0
}

func (x *TailscaleSSHStart) GetHostKeys() []string {
	if x != nil {
		return x.HostKeys
	}
	return nil
}

func (x *TailscaleSSHStart) GetForwardAgent() bool {
	if x != nil {
		return x.ForwardAgent
	}
	return false
}

type TailscaleSSHInput struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Data          []byte                 `protobuf:"bytes,1,opt,name=data,proto3" json:"data,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *TailscaleSSHInput) Reset() {
	*x = TailscaleSSHInput{}
	mi := &file_daemon_started_service_proto_msgTypes[41]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *TailscaleSSHInput) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*TailscaleSSHInput) ProtoMessage() {}

func (x *TailscaleSSHInput) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[41]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use TailscaleSSHInput.ProtoReflect.Descriptor instead.
func (*TailscaleSSHInput) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{41}
}

func (x *TailscaleSSHInput) GetData() []byte {
	if x != nil {
		return x.Data
	}
	return nil
}

type TailscaleSSHResize struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Columns       int32                  `protobuf:"varint,1,opt,name=columns,proto3" json:"columns,omitempty"`
	Rows          int32                  `protobuf:"varint,2,opt,name=rows,proto3" json:"rows,omitempty"`
	WidthPixels   int32                  `protobuf:"varint,3,opt,name=widthPixels,proto3" json:"widthPixels,omitempty"`
	HeightPixels  int32                  `protobuf:"varint,4,opt,name=heightPixels,proto3" json:"heightPixels,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *TailscaleSSHResize) Reset() {
	*x = TailscaleSSHResize{}
	mi := &file_daemon_started_service_proto_msgTypes[42]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *TailscaleSSHResize) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*TailscaleSSHResize) ProtoMessage() {}

func (x *TailscaleSSHResize) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[42]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use TailscaleSSHResize.ProtoReflect.Descriptor instead.
func (*TailscaleSSHResize) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{42}
}

func (x *TailscaleSSHResize) GetColumns() int32 {
	if x != nil {
		return x.Columns
	}
	return 0
}

func (x *TailscaleSSHResize) GetRows() int32 {
	if x != nil {
		return x.Rows
	}
	return 0
}

func (x *TailscaleSSHResize) GetWidthPixels() int32 {
	if x != nil {
		return x.WidthPixels
	}
	return 0
}

func (x *TailscaleSSHResize) GetHeightPixels() int32 {
	if x != nil {
		return x.HeightPixels
	}
	return 0
}

type TailscaleSSHServerMessage struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// Types that are valid to be assigned to Message:
	//
	//	*TailscaleSSHServerMessage_AuthBanner
	//	*TailscaleSSHServerMessage_Ready
	//	*TailscaleSSHServerMessage_Output
	//	*TailscaleSSHServerMessage_Exit
	//	*TailscaleSSHServerMessage_Error
	Message       isTailscaleSSHServerMessage_Message `protobuf_oneof:"message"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *TailscaleSSHServerMessage) Reset() {
	*x = TailscaleSSHServerMessage{}
	mi := &file_daemon_started_service_proto_msgTypes[43]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *TailscaleSSHServerMessage) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*TailscaleSSHServerMessage) ProtoMessage() {}

func (x *TailscaleSSHServerMessage) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[43]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use TailscaleSSHServerMessage.ProtoReflect.Descriptor instead.
func (*TailscaleSSHServerMessage) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{43}
}

func (x *TailscaleSSHServerMessage) GetMessage() isTailscaleSSHServerMessage_Message {
	if x != nil {
		return x.Message
	}
	return nil
}

func (x *TailscaleSSHServerMessage) GetAuthBanner() *TailscaleSSHAuthBanner {
	if x != nil {
		if x, ok := x.Message.(*TailscaleSSHServerMessage_AuthBanner); ok {
			return x.AuthBanner
		}
	}
	return nil
}

func (x *TailscaleSSHServerMessage) GetReady() *TailscaleSSHReady {
	if x != nil {
		if x, ok := x.Message.(*TailscaleSSHServerMessage_Ready); ok {
			return x.Ready
		}
	}
	return nil
}

func (x *TailscaleSSHServerMessage) GetOutput() *TailscaleSSHOutput {
	if x != nil {
		if x, ok := x.Message.(*TailscaleSSHServerMessage_Output); ok {
			return x.Output
		}
	}
	return nil
}

func (x *TailscaleSSHServerMessage) GetExit() *TailscaleSSHExit {
	if x != nil {
		if x, ok := x.Message.(*TailscaleSSHServerMessage_Exit); ok {
			return x.Exit
		}
	}
	return nil
}

func (x *TailscaleSSHServerMessage) GetError() *TailscaleSSHError {
	if x != nil {
		if x, ok := x.Message.(*TailscaleSSHServerMessage_Error); ok {
			return x.Error
		}
	}
	return nil
}

type isTailscaleSSHServerMessage_Message interface {
	isTailscaleSSHServerMessage_Message()
}

type TailscaleSSHServerMessage_AuthBanner struct {
	AuthBanner *TailscaleSSHAuthBanner `protobuf:"bytes,1,opt,name=authBanner,proto3,oneof"`
}

type TailscaleSSHServerMessage_Ready struct {
	Ready *TailscaleSSHReady `protobuf:"bytes,2,opt,name=ready,proto3,oneof"`
}

type TailscaleSSHServerMessage_Output struct {
	Output *TailscaleSSHOutput `protobuf:"bytes,3,opt,name=output,proto3,oneof"`
}

type TailscaleSSHServerMessage_Exit struct {
	Exit *TailscaleSSHExit `protobuf:"bytes,4,opt,name=exit,proto3,oneof"`
}

type TailscaleSSHServerMessage_Error struct {
	Error *TailscaleSSHError `protobuf:"bytes,5,opt,name=error,proto3,oneof"`
}

func (*TailscaleSSHServerMessage_AuthBanner) isTailscaleSSHServerMessage_Message() {}

func (*TailscaleSSHServerMessage_Ready) isTailscaleSSHServerMessage_Message() {}

func (*TailscaleSSHServerMessage_Output) isTailscaleSSHServerMessage_Message() {}

func (*TailscaleSSHServerMessage_Exit) isTailscaleSSHServerMessage_Message() {}

func (*TailscaleSSHServerMessage_Error) isTailscaleSSHServerMessage_Message() {}

type TailscaleSSHAuthBanner struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Message       string                 `protobuf:"bytes,1,opt,name=message,proto3" json:"message,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *TailscaleSSHAuthBanner) Reset() {
	*x = TailscaleSSHAuthBanner{}
	mi := &file_daemon_started_service_proto_msgTypes[44]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *TailscaleSSHAuthBanner) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*TailscaleSSHAuthBanner) ProtoMessage() {}

func (x *TailscaleSSHAuthBanner) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[44]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use TailscaleSSHAuthBanner.ProtoReflect.Descriptor instead.
func (*TailscaleSSHAuthBanner) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{44}
}

func (x *TailscaleSSHAuthBanner) GetMessage() string {
	if x != nil {
		return x.Message
	}
	return ""
}

type TailscaleSSHReady struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *TailscaleSSHReady) Reset() {
	*x = TailscaleSSHReady{}
	mi := &file_daemon_started_service_proto_msgTypes[45]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *TailscaleSSHReady) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*TailscaleSSHReady) ProtoMessage() {}

func (x *TailscaleSSHReady) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[45]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use TailscaleSSHReady.ProtoReflect.Descriptor instead.
func (*TailscaleSSHReady) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{45}
}

type TailscaleSSHOutput struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Data          []byte                 `protobuf:"bytes,1,opt,name=data,proto3" json:"data,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *TailscaleSSHOutput) Reset() {
	*x = TailscaleSSHOutput{}
	mi := &file_daemon_started_service_proto_msgTypes[46]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *TailscaleSSHOutput) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*TailscaleSSHOutput) ProtoMessage() {}

func (x *TailscaleSSHOutput) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[46]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use TailscaleSSHOutput.ProtoReflect.Descriptor instead.
func (*TailscaleSSHOutput) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{46}
}

func (x *TailscaleSSHOutput) GetData() []byte {
	if x != nil {
		return x.Data
	}
	return nil
}

type TailscaleSSHExit struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	ExitCode      int32                  `protobuf:"varint,1,opt,name=exitCode,proto3" json:"exitCode,omitempty"`
	Signal        string                 `protobuf:"bytes,2,opt,name=signal,proto3" json:"signal,omitempty"`
	ErrorMessage  string                 `protobuf:"bytes,3,opt,name=errorMessage,proto3" json:"errorMessage,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *TailscaleSSHExit) Reset() {
	*x = TailscaleSSHExit{}
	mi := &file_daemon_started_service_proto_msgTypes[47]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *TailscaleSSHExit) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*TailscaleSSHExit) ProtoMessage() {}

func (x *TailscaleSSHExit) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[47]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use TailscaleSSHExit.ProtoReflect.Descriptor instead.
func (*TailscaleSSHExit) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{47}
}

func (x *TailscaleSSHExit) GetExitCode() int32 {
	if x != nil {
		return x.ExitCode
	}
	return 0
}

func (x *TailscaleSSHExit) GetSignal() string {
	if x != nil {
		return x.Signal
	}
	return ""
}

func (x *TailscaleSSHExit) GetErrorMessage() string {
	if x != nil {
		return x.ErrorMessage
	}
	return ""
}

type TailscaleSSHError struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Message       string                 `protobuf:"bytes,1,opt,name=message,proto3" json:"message,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *TailscaleSSHError) Reset() {
	*x = TailscaleSSHError{}
	mi := &file_daemon_started_service_proto_msgTypes[48]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *TailscaleSSHError) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*TailscaleSSHError) ProtoMessage() {}

func (x *TailscaleSSHError) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[48]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use TailscaleSSHError.ProtoReflect.Descriptor instead.
func (*TailscaleSSHError) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{48}
}

func (x *TailscaleSSHError) GetMessage() string {
	if x != nil {
		return x.Message
	}
	return ""
}

type SubscribeTaildropInboxRequest struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	EndpointTag   string                 `protobuf:"bytes,1,opt,name=endpointTag,proto3" json:"endpointTag,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *SubscribeTaildropInboxRequest) Reset() {
	*x = SubscribeTaildropInboxRequest{}
	mi := &file_daemon_started_service_proto_msgTypes[49]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *SubscribeTaildropInboxRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*SubscribeTaildropInboxRequest) ProtoMessage() {}

func (x *SubscribeTaildropInboxRequest) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[49]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use SubscribeTaildropInboxRequest.ProtoReflect.Descriptor instead.
func (*SubscribeTaildropInboxRequest) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{49}
}

func (x *SubscribeTaildropInboxRequest) GetEndpointTag() string {
	if x != nil {
		return x.EndpointTag
	}
	return ""
}

type MarkTaildropInboxReadRequest struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	EndpointTag   string                 `protobuf:"bytes,1,opt,name=endpointTag,proto3" json:"endpointTag,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *MarkTaildropInboxReadRequest) Reset() {
	*x = MarkTaildropInboxReadRequest{}
	mi := &file_daemon_started_service_proto_msgTypes[50]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *MarkTaildropInboxReadRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*MarkTaildropInboxReadRequest) ProtoMessage() {}

func (x *MarkTaildropInboxReadRequest) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[50]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use MarkTaildropInboxReadRequest.ProtoReflect.Descriptor instead.
func (*MarkTaildropInboxReadRequest) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{50}
}

func (x *MarkTaildropInboxReadRequest) GetEndpointTag() string {
	if x != nil {
		return x.EndpointTag
	}
	return ""
}

type TaildropInbox struct {
	state         protoimpl.MessageState   `protogen:"open.v1"`
	EndpointTag   string                   `protobuf:"bytes,1,opt,name=endpointTag,proto3" json:"endpointTag,omitempty"`
	Files         []*TaildropFile          `protobuf:"bytes,2,rep,name=files,proto3" json:"files,omitempty"`
	Receiving     []*TaildropReceivingFile `protobuf:"bytes,3,rep,name=receiving,proto3" json:"receiving,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *TaildropInbox) Reset() {
	*x = TaildropInbox{}
	mi := &file_daemon_started_service_proto_msgTypes[51]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *TaildropInbox) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*TaildropInbox) ProtoMessage() {}

func (x *TaildropInbox) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[51]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use TaildropInbox.ProtoReflect.Descriptor instead.
func (*TaildropInbox) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{51}
}

func (x *TaildropInbox) GetEndpointTag() string {
	if x != nil {
		return x.EndpointTag
	}
	return ""
}

func (x *TaildropInbox) GetFiles() []*TaildropFile {
	if x != nil {
		return x.Files
	}
	return nil
}

func (x *TaildropInbox) GetReceiving() []*TaildropReceivingFile {
	if x != nil {
		return x.Receiving
	}
	return nil
}

type TaildropFile struct {
	state      protoimpl.MessageState `protogen:"open.v1"`
	Name       string                 `protobuf:"bytes,1,opt,name=name,proto3" json:"name,omitempty"`
	Size       int64                  `protobuf:"varint,2,opt,name=size,proto3" json:"size,omitempty"`
	SenderName string                 `protobuf:"bytes,3,opt,name=senderName,proto3" json:"senderName,omitempty"`
	ModifiedAt int64                  `protobuf:"varint,4,opt,name=modifiedAt,proto3" json:"modifiedAt,omitempty"`
	// lx:begin lx_command
	// Stable node ID of the sender; empty for files received before the core
	// restarted, like senderName. lx: SPEC 149.
	SenderID      string `protobuf:"bytes,5,opt,name=senderID,proto3" json:"senderID,omitempty"` // lx:end lx_command
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *TaildropFile) Reset() {
	*x = TaildropFile{}
	mi := &file_daemon_started_service_proto_msgTypes[52]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *TaildropFile) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*TaildropFile) ProtoMessage() {}

func (x *TaildropFile) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[52]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use TaildropFile.ProtoReflect.Descriptor instead.
func (*TaildropFile) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{52}
}

func (x *TaildropFile) GetName() string {
	if x != nil {
		return x.Name
	}
	return ""
}

func (x *TaildropFile) GetSize() int64 {
	if x != nil {
		return x.Size
	}
	return 0
}

func (x *TaildropFile) GetSenderName() string {
	if x != nil {
		return x.SenderName
	}
	return ""
}

func (x *TaildropFile) GetModifiedAt() int64 {
	if x != nil {
		return x.ModifiedAt
	}
	return 0
}

func (x *TaildropFile) GetSenderID() string {
	if x != nil {
		return x.SenderID
	}
	return ""
}

type TaildropReceivingFile struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Name          string                 `protobuf:"bytes,1,opt,name=name,proto3" json:"name,omitempty"`
	Size          int64                  `protobuf:"varint,2,opt,name=size,proto3" json:"size,omitempty"`
	ReceivedBytes int64                  `protobuf:"varint,3,opt,name=receivedBytes,proto3" json:"receivedBytes,omitempty"`
	SenderID      string                 `protobuf:"bytes,4,opt,name=senderID,proto3" json:"senderID,omitempty"`
	SenderName    string                 `protobuf:"bytes,5,opt,name=senderName,proto3" json:"senderName,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *TaildropReceivingFile) Reset() {
	*x = TaildropReceivingFile{}
	mi := &file_daemon_started_service_proto_msgTypes[53]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *TaildropReceivingFile) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*TaildropReceivingFile) ProtoMessage() {}

func (x *TaildropReceivingFile) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[53]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use TaildropReceivingFile.ProtoReflect.Descriptor instead.
func (*TaildropReceivingFile) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{53}
}

func (x *TaildropReceivingFile) GetName() string {
	if x != nil {
		return x.Name
	}
	return ""
}

func (x *TaildropReceivingFile) GetSize() int64 {
	if x != nil {
		return x.Size
	}
	return 0
}

func (x *TaildropReceivingFile) GetReceivedBytes() int64 {
	if x != nil {
		return x.ReceivedBytes
	}
	return 0
}

func (x *TaildropReceivingFile) GetSenderID() string {
	if x != nil {
		return x.SenderID
	}
	return ""
}

func (x *TaildropReceivingFile) GetSenderName() string {
	if x != nil {
		return x.SenderName
	}
	return ""
}

type TaildropSendClientMessage struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// Types that are valid to be assigned to Message:
	//
	//	*TaildropSendClientMessage_Start
	//	*TaildropSendClientMessage_Chunk
	//	*TaildropSendClientMessage_FileDone
	Message       isTaildropSendClientMessage_Message `protobuf_oneof:"message"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *TaildropSendClientMessage) Reset() {
	*x = TaildropSendClientMessage{}
	mi := &file_daemon_started_service_proto_msgTypes[54]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *TaildropSendClientMessage) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*TaildropSendClientMessage) ProtoMessage() {}

func (x *TaildropSendClientMessage) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[54]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use TaildropSendClientMessage.ProtoReflect.Descriptor instead.
func (*TaildropSendClientMessage) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{54}
}

func (x *TaildropSendClientMessage) GetMessage() isTaildropSendClientMessage_Message {
	if x != nil {
		return x.Message
	}
	return nil
}

func (x *TaildropSendClientMessage) GetStart() *TaildropSendStart {
	if x != nil {
		if x, ok := x.Message.(*TaildropSendClientMessage_Start); ok {
			return x.Start
		}
	}
	return nil
}

func (x *TaildropSendClientMessage) GetChunk() *TaildropFileChunk {
	if x != nil {
		if x, ok := x.Message.(*TaildropSendClientMessage_Chunk); ok {
			return x.Chunk
		}
	}
	return nil
}

func (x *TaildropSendClientMessage) GetFileDone() *TaildropFileDone {
	if x != nil {
		if x, ok := x.Message.(*TaildropSendClientMessage_FileDone); ok {
			return x.FileDone
		}
	}
	return nil
}

type isTaildropSendClientMessage_Message interface {
	isTaildropSendClientMessage_Message()
}

type TaildropSendClientMessage_Start struct {
	Start *TaildropSendStart `protobuf:"bytes,1,opt,name=start,proto3,oneof"`
}

type TaildropSendClientMessage_Chunk struct {
	Chunk *TaildropFileChunk `protobuf:"bytes,2,opt,name=chunk,proto3,oneof"`
}

type TaildropSendClientMessage_FileDone struct {
	FileDone *TaildropFileDone `protobuf:"bytes,3,opt,name=fileDone,proto3,oneof"`
}

func (*TaildropSendClientMessage_Start) isTaildropSendClientMessage_Message() {}

func (*TaildropSendClientMessage_Chunk) isTaildropSendClientMessage_Message() {}

func (*TaildropSendClientMessage_FileDone) isTaildropSendClientMessage_Message() {}

type TaildropSendStart struct {
	state         protoimpl.MessageState  `protogen:"open.v1"`
	EndpointTag   string                  `protobuf:"bytes,1,opt,name=endpointTag,proto3" json:"endpointTag,omitempty"`
	PeerStableID  string                  `protobuf:"bytes,2,opt,name=peerStableID,proto3" json:"peerStableID,omitempty"`
	Files         []*TaildropOutgoingFile `protobuf:"bytes,3,rep,name=files,proto3" json:"files,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *TaildropSendStart) Reset() {
	*x = TaildropSendStart{}
	mi := &file_daemon_started_service_proto_msgTypes[55]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *TaildropSendStart) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*TaildropSendStart) ProtoMessage() {}

func (x *TaildropSendStart) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[55]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use TaildropSendStart.ProtoReflect.Descriptor instead.
func (*TaildropSendStart) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{55}
}

func (x *TaildropSendStart) GetEndpointTag() string {
	if x != nil {
		return x.EndpointTag
	}
	return ""
}

func (x *TaildropSendStart) GetPeerStableID() string {
	if x != nil {
		return x.PeerStableID
	}
	return ""
}

func (x *TaildropSendStart) GetFiles() []*TaildropOutgoingFile {
	if x != nil {
		return x.Files
	}
	return nil
}

type TaildropOutgoingFile struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Name          string                 `protobuf:"bytes,1,opt,name=name,proto3" json:"name,omitempty"`
	Size          int64                  `protobuf:"varint,2,opt,name=size,proto3" json:"size,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *TaildropOutgoingFile) Reset() {
	*x = TaildropOutgoingFile{}
	mi := &file_daemon_started_service_proto_msgTypes[56]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *TaildropOutgoingFile) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*TaildropOutgoingFile) ProtoMessage() {}

func (x *TaildropOutgoingFile) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[56]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use TaildropOutgoingFile.ProtoReflect.Descriptor instead.
func (*TaildropOutgoingFile) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{56}
}

func (x *TaildropOutgoingFile) GetName() string {
	if x != nil {
		return x.Name
	}
	return ""
}

func (x *TaildropOutgoingFile) GetSize() int64 {
	if x != nil {
		return x.Size
	}
	return 0
}

type TaildropFileChunk struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Data          []byte                 `protobuf:"bytes,1,opt,name=data,proto3" json:"data,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *TaildropFileChunk) Reset() {
	*x = TaildropFileChunk{}
	mi := &file_daemon_started_service_proto_msgTypes[57]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *TaildropFileChunk) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*TaildropFileChunk) ProtoMessage() {}

func (x *TaildropFileChunk) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[57]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use TaildropFileChunk.ProtoReflect.Descriptor instead.
func (*TaildropFileChunk) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{57}
}

func (x *TaildropFileChunk) GetData() []byte {
	if x != nil {
		return x.Data
	}
	return nil
}

type TaildropFileDone struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *TaildropFileDone) Reset() {
	*x = TaildropFileDone{}
	mi := &file_daemon_started_service_proto_msgTypes[58]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *TaildropFileDone) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*TaildropFileDone) ProtoMessage() {}

func (x *TaildropFileDone) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[58]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use TaildropFileDone.ProtoReflect.Descriptor instead.
func (*TaildropFileDone) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{58}
}

type TaildropSendServerMessage struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// Types that are valid to be assigned to Message:
	//
	//	*TaildropSendServerMessage_Progress
	//	*TaildropSendServerMessage_ReceivedBytes
	Message       isTaildropSendServerMessage_Message `protobuf_oneof:"message"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *TaildropSendServerMessage) Reset() {
	*x = TaildropSendServerMessage{}
	mi := &file_daemon_started_service_proto_msgTypes[59]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *TaildropSendServerMessage) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*TaildropSendServerMessage) ProtoMessage() {}

func (x *TaildropSendServerMessage) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[59]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use TaildropSendServerMessage.ProtoReflect.Descriptor instead.
func (*TaildropSendServerMessage) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{59}
}

func (x *TaildropSendServerMessage) GetMessage() isTaildropSendServerMessage_Message {
	if x != nil {
		return x.Message
	}
	return nil
}

func (x *TaildropSendServerMessage) GetProgress() *TaildropSendProgress {
	if x != nil {
		if x, ok := x.Message.(*TaildropSendServerMessage_Progress); ok {
			return x.Progress
		}
	}
	return nil
}

func (x *TaildropSendServerMessage) GetReceivedBytes() int64 {
	if x != nil {
		if x, ok := x.Message.(*TaildropSendServerMessage_ReceivedBytes); ok {
			return x.ReceivedBytes
		}
	}
	return 0
}

type isTaildropSendServerMessage_Message interface {
	isTaildropSendServerMessage_Message()
}

type TaildropSendServerMessage_Progress struct {
	Progress *TaildropSendProgress `protobuf:"bytes,1,opt,name=progress,proto3,oneof"`
}

type TaildropSendServerMessage_ReceivedBytes struct {
	ReceivedBytes int64 `protobuf:"varint,2,opt,name=receivedBytes,proto3,oneof"`
}

func (*TaildropSendServerMessage_Progress) isTaildropSendServerMessage_Message() {}

func (*TaildropSendServerMessage_ReceivedBytes) isTaildropSendServerMessage_Message() {}

type TaildropSendProgress struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	FileIndex     int32                  `protobuf:"varint,1,opt,name=fileIndex,proto3" json:"fileIndex,omitempty"`
	SentBytes     int64                  `protobuf:"varint,2,opt,name=sentBytes,proto3" json:"sentBytes,omitempty"`
	FileCompleted bool                   `protobuf:"varint,3,opt,name=fileCompleted,proto3" json:"fileCompleted,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *TaildropSendProgress) Reset() {
	*x = TaildropSendProgress{}
	mi := &file_daemon_started_service_proto_msgTypes[60]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *TaildropSendProgress) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*TaildropSendProgress) ProtoMessage() {}

func (x *TaildropSendProgress) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[60]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use TaildropSendProgress.ProtoReflect.Descriptor instead.
func (*TaildropSendProgress) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{60}
}

func (x *TaildropSendProgress) GetFileIndex() int32 {
	if x != nil {
		return x.FileIndex
	}
	return 0
}

func (x *TaildropSendProgress) GetSentBytes() int64 {
	if x != nil {
		return x.SentBytes
	}
	return 0
}

func (x *TaildropSendProgress) GetFileCompleted() bool {
	if x != nil {
		return x.FileCompleted
	}
	return false
}

type DownloadTaildropFileRequest struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	EndpointTag   string                 `protobuf:"bytes,1,opt,name=endpointTag,proto3" json:"endpointTag,omitempty"`
	Name          string                 `protobuf:"bytes,2,opt,name=name,proto3" json:"name,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *DownloadTaildropFileRequest) Reset() {
	*x = DownloadTaildropFileRequest{}
	mi := &file_daemon_started_service_proto_msgTypes[61]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *DownloadTaildropFileRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*DownloadTaildropFileRequest) ProtoMessage() {}

func (x *DownloadTaildropFileRequest) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[61]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use DownloadTaildropFileRequest.ProtoReflect.Descriptor instead.
func (*DownloadTaildropFileRequest) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{61}
}

func (x *DownloadTaildropFileRequest) GetEndpointTag() string {
	if x != nil {
		return x.EndpointTag
	}
	return ""
}

func (x *DownloadTaildropFileRequest) GetName() string {
	if x != nil {
		return x.Name
	}
	return ""
}

type DownloadTaildropFileChunk struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Size          int64                  `protobuf:"varint,1,opt,name=size,proto3" json:"size,omitempty"`
	Data          []byte                 `protobuf:"bytes,2,opt,name=data,proto3" json:"data,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *DownloadTaildropFileChunk) Reset() {
	*x = DownloadTaildropFileChunk{}
	mi := &file_daemon_started_service_proto_msgTypes[62]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *DownloadTaildropFileChunk) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*DownloadTaildropFileChunk) ProtoMessage() {}

func (x *DownloadTaildropFileChunk) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[62]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use DownloadTaildropFileChunk.ProtoReflect.Descriptor instead.
func (*DownloadTaildropFileChunk) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{62}
}

func (x *DownloadTaildropFileChunk) GetSize() int64 {
	if x != nil {
		return x.Size
	}
	return 0
}

func (x *DownloadTaildropFileChunk) GetData() []byte {
	if x != nil {
		return x.Data
	}
	return nil
}

type DeleteTaildropFileRequest struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	EndpointTag   string                 `protobuf:"bytes,1,opt,name=endpointTag,proto3" json:"endpointTag,omitempty"`
	Name          string                 `protobuf:"bytes,2,opt,name=name,proto3" json:"name,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *DeleteTaildropFileRequest) Reset() {
	*x = DeleteTaildropFileRequest{}
	mi := &file_daemon_started_service_proto_msgTypes[63]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *DeleteTaildropFileRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*DeleteTaildropFileRequest) ProtoMessage() {}

func (x *DeleteTaildropFileRequest) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[63]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use DeleteTaildropFileRequest.ProtoReflect.Descriptor instead.
func (*DeleteTaildropFileRequest) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{63}
}

func (x *DeleteTaildropFileRequest) GetEndpointTag() string {
	if x != nil {
		return x.EndpointTag
	}
	return ""
}

func (x *DeleteTaildropFileRequest) GetName() string {
	if x != nil {
		return x.Name
	}
	return ""
}

type CancelTaildropReceivingRequest struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	EndpointTag   string                 `protobuf:"bytes,1,opt,name=endpointTag,proto3" json:"endpointTag,omitempty"`
	SenderID      string                 `protobuf:"bytes,2,opt,name=senderID,proto3" json:"senderID,omitempty"`
	Name          string                 `protobuf:"bytes,3,opt,name=name,proto3" json:"name,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *CancelTaildropReceivingRequest) Reset() {
	*x = CancelTaildropReceivingRequest{}
	mi := &file_daemon_started_service_proto_msgTypes[64]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *CancelTaildropReceivingRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*CancelTaildropReceivingRequest) ProtoMessage() {}

func (x *CancelTaildropReceivingRequest) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[64]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use CancelTaildropReceivingRequest.ProtoReflect.Descriptor instead.
func (*CancelTaildropReceivingRequest) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{64}
}

func (x *CancelTaildropReceivingRequest) GetEndpointTag() string {
	if x != nil {
		return x.EndpointTag
	}
	return ""
}

func (x *CancelTaildropReceivingRequest) GetSenderID() string {
	if x != nil {
		return x.SenderID
	}
	return ""
}

func (x *CancelTaildropReceivingRequest) GetName() string {
	if x != nil {
		return x.Name
	}
	return ""
}

type USBProviderMessage struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// Types that are valid to be assigned to Message:
	//
	//	*USBProviderMessage_Attach
	//	*USBProviderMessage_Detach
	//	*USBProviderMessage_UrbResponse
	Message       isUSBProviderMessage_Message `protobuf_oneof:"message"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *USBProviderMessage) Reset() {
	*x = USBProviderMessage{}
	mi := &file_daemon_started_service_proto_msgTypes[65]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *USBProviderMessage) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*USBProviderMessage) ProtoMessage() {}

func (x *USBProviderMessage) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[65]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use USBProviderMessage.ProtoReflect.Descriptor instead.
func (*USBProviderMessage) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{65}
}

func (x *USBProviderMessage) GetMessage() isUSBProviderMessage_Message {
	if x != nil {
		return x.Message
	}
	return nil
}

func (x *USBProviderMessage) GetAttach() *USBDeviceAttach {
	if x != nil {
		if x, ok := x.Message.(*USBProviderMessage_Attach); ok {
			return x.Attach
		}
	}
	return nil
}

func (x *USBProviderMessage) GetDetach() *USBDeviceDetach {
	if x != nil {
		if x, ok := x.Message.(*USBProviderMessage_Detach); ok {
			return x.Detach
		}
	}
	return nil
}

func (x *USBProviderMessage) GetUrbResponse() *USBURBResponse {
	if x != nil {
		if x, ok := x.Message.(*USBProviderMessage_UrbResponse); ok {
			return x.UrbResponse
		}
	}
	return nil
}

type isUSBProviderMessage_Message interface {
	isUSBProviderMessage_Message()
}

type USBProviderMessage_Attach struct {
	Attach *USBDeviceAttach `protobuf:"bytes,1,opt,name=attach,proto3,oneof"`
}

type USBProviderMessage_Detach struct {
	Detach *USBDeviceDetach `protobuf:"bytes,2,opt,name=detach,proto3,oneof"`
}

type USBProviderMessage_UrbResponse struct {
	UrbResponse *USBURBResponse `protobuf:"bytes,3,opt,name=urbResponse,proto3,oneof"`
}

func (*USBProviderMessage_Attach) isUSBProviderMessage_Message() {}

func (*USBProviderMessage_Detach) isUSBProviderMessage_Message() {}

func (*USBProviderMessage_UrbResponse) isUSBProviderMessage_Message() {}

type USBServerMessage struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// Types that are valid to be assigned to Message:
	//
	//	*USBServerMessage_Ready
	//	*USBServerMessage_UrbRequest
	//	*USBServerMessage_Abort
	//	*USBServerMessage_Error
	Message       isUSBServerMessage_Message `protobuf_oneof:"message"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *USBServerMessage) Reset() {
	*x = USBServerMessage{}
	mi := &file_daemon_started_service_proto_msgTypes[66]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *USBServerMessage) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*USBServerMessage) ProtoMessage() {}

func (x *USBServerMessage) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[66]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use USBServerMessage.ProtoReflect.Descriptor instead.
func (*USBServerMessage) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{66}
}

func (x *USBServerMessage) GetMessage() isUSBServerMessage_Message {
	if x != nil {
		return x.Message
	}
	return nil
}

func (x *USBServerMessage) GetReady() *USBDeviceReady {
	if x != nil {
		if x, ok := x.Message.(*USBServerMessage_Ready); ok {
			return x.Ready
		}
	}
	return nil
}

func (x *USBServerMessage) GetUrbRequest() *USBURBRequest {
	if x != nil {
		if x, ok := x.Message.(*USBServerMessage_UrbRequest); ok {
			return x.UrbRequest
		}
	}
	return nil
}

func (x *USBServerMessage) GetAbort() *USBEndpointAbort {
	if x != nil {
		if x, ok := x.Message.(*USBServerMessage_Abort); ok {
			return x.Abort
		}
	}
	return nil
}

func (x *USBServerMessage) GetError() *USBError {
	if x != nil {
		if x, ok := x.Message.(*USBServerMessage_Error); ok {
			return x.Error
		}
	}
	return nil
}

type isUSBServerMessage_Message interface {
	isUSBServerMessage_Message()
}

type USBServerMessage_Ready struct {
	Ready *USBDeviceReady `protobuf:"bytes,1,opt,name=ready,proto3,oneof"`
}

type USBServerMessage_UrbRequest struct {
	UrbRequest *USBURBRequest `protobuf:"bytes,2,opt,name=urbRequest,proto3,oneof"`
}

type USBServerMessage_Abort struct {
	Abort *USBEndpointAbort `protobuf:"bytes,3,opt,name=abort,proto3,oneof"`
}

type USBServerMessage_Error struct {
	Error *USBError `protobuf:"bytes,4,opt,name=error,proto3,oneof"`
}

func (*USBServerMessage_Ready) isUSBServerMessage_Message() {}

func (*USBServerMessage_UrbRequest) isUSBServerMessage_Message() {}

func (*USBServerMessage_Abort) isUSBServerMessage_Message() {}

func (*USBServerMessage_Error) isUSBServerMessage_Message() {}

type USBDeviceDescriptor struct {
	state              protoimpl.MessageState `protogen:"open.v1"`
	DeviceId           string                 `protobuf:"bytes,1,opt,name=deviceId,proto3" json:"deviceId,omitempty"`
	BusNum             uint32                 `protobuf:"varint,2,opt,name=busNum,proto3" json:"busNum,omitempty"`
	DevNum             uint32                 `protobuf:"varint,3,opt,name=devNum,proto3" json:"devNum,omitempty"`
	Speed              uint32                 `protobuf:"varint,4,opt,name=speed,proto3" json:"speed,omitempty"`
	VendorId           uint32                 `protobuf:"varint,5,opt,name=vendorId,proto3" json:"vendorId,omitempty"`
	ProductId          uint32                 `protobuf:"varint,6,opt,name=productId,proto3" json:"productId,omitempty"`
	BcdDevice          uint32                 `protobuf:"varint,7,opt,name=bcdDevice,proto3" json:"bcdDevice,omitempty"`
	DeviceClass        uint32                 `protobuf:"varint,8,opt,name=deviceClass,proto3" json:"deviceClass,omitempty"`
	DeviceSubClass     uint32                 `protobuf:"varint,9,opt,name=deviceSubClass,proto3" json:"deviceSubClass,omitempty"`
	DeviceProtocol     uint32                 `protobuf:"varint,10,opt,name=deviceProtocol,proto3" json:"deviceProtocol,omitempty"`
	ConfigurationValue uint32                 `protobuf:"varint,11,opt,name=configurationValue,proto3" json:"configurationValue,omitempty"`
	NumConfigurations  uint32                 `protobuf:"varint,12,opt,name=numConfigurations,proto3" json:"numConfigurations,omitempty"`
	Interfaces         []*USBInterface        `protobuf:"bytes,13,rep,name=interfaces,proto3" json:"interfaces,omitempty"`
	Serial             string                 `protobuf:"bytes,14,opt,name=serial,proto3" json:"serial,omitempty"`
	Product            string                 `protobuf:"bytes,15,opt,name=product,proto3" json:"product,omitempty"`
	unknownFields      protoimpl.UnknownFields
	sizeCache          protoimpl.SizeCache
}

func (x *USBDeviceDescriptor) Reset() {
	*x = USBDeviceDescriptor{}
	mi := &file_daemon_started_service_proto_msgTypes[67]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *USBDeviceDescriptor) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*USBDeviceDescriptor) ProtoMessage() {}

func (x *USBDeviceDescriptor) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[67]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use USBDeviceDescriptor.ProtoReflect.Descriptor instead.
func (*USBDeviceDescriptor) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{67}
}

func (x *USBDeviceDescriptor) GetDeviceId() string {
	if x != nil {
		return x.DeviceId
	}
	return ""
}

func (x *USBDeviceDescriptor) GetBusNum() uint32 {
	if x != nil {
		return x.BusNum
	}
	return 0
}

func (x *USBDeviceDescriptor) GetDevNum() uint32 {
	if x != nil {
		return x.DevNum
	}
	return 0
}

func (x *USBDeviceDescriptor) GetSpeed() uint32 {
	if x != nil {
		return x.Speed
	}
	return 0
}

func (x *USBDeviceDescriptor) GetVendorId() uint32 {
	if x != nil {
		return x.VendorId
	}
	return 0
}

func (x *USBDeviceDescriptor) GetProductId() uint32 {
	if x != nil {
		return x.ProductId
	}
	return 0
}

func (x *USBDeviceDescriptor) GetBcdDevice() uint32 {
	if x != nil {
		return x.BcdDevice
	}
	return 0
}

func (x *USBDeviceDescriptor) GetDeviceClass() uint32 {
	if x != nil {
		return x.DeviceClass
	}
	return 0
}

func (x *USBDeviceDescriptor) GetDeviceSubClass() uint32 {
	if x != nil {
		return x.DeviceSubClass
	}
	return 0
}

func (x *USBDeviceDescriptor) GetDeviceProtocol() uint32 {
	if x != nil {
		return x.DeviceProtocol
	}
	return 0
}

func (x *USBDeviceDescriptor) GetConfigurationValue() uint32 {
	if x != nil {
		return x.ConfigurationValue
	}
	return 0
}

func (x *USBDeviceDescriptor) GetNumConfigurations() uint32 {
	if x != nil {
		return x.NumConfigurations
	}
	return 0
}

func (x *USBDeviceDescriptor) GetInterfaces() []*USBInterface {
	if x != nil {
		return x.Interfaces
	}
	return nil
}

func (x *USBDeviceDescriptor) GetSerial() string {
	if x != nil {
		return x.Serial
	}
	return ""
}

func (x *USBDeviceDescriptor) GetProduct() string {
	if x != nil {
		return x.Product
	}
	return ""
}

type USBDeviceAttach struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	ServerTag     string                 `protobuf:"bytes,1,opt,name=serverTag,proto3" json:"serverTag,omitempty"`
	Descriptor_   *USBDeviceDescriptor   `protobuf:"bytes,2,opt,name=descriptor,proto3" json:"descriptor,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *USBDeviceAttach) Reset() {
	*x = USBDeviceAttach{}
	mi := &file_daemon_started_service_proto_msgTypes[68]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *USBDeviceAttach) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*USBDeviceAttach) ProtoMessage() {}

func (x *USBDeviceAttach) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[68]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use USBDeviceAttach.ProtoReflect.Descriptor instead.
func (*USBDeviceAttach) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{68}
}

func (x *USBDeviceAttach) GetServerTag() string {
	if x != nil {
		return x.ServerTag
	}
	return ""
}

func (x *USBDeviceAttach) GetDescriptor_() *USBDeviceDescriptor {
	if x != nil {
		return x.Descriptor_
	}
	return nil
}

type USBInterface struct {
	state             protoimpl.MessageState `protogen:"open.v1"`
	InterfaceClass    uint32                 `protobuf:"varint,1,opt,name=interfaceClass,proto3" json:"interfaceClass,omitempty"`
	InterfaceSubClass uint32                 `protobuf:"varint,2,opt,name=interfaceSubClass,proto3" json:"interfaceSubClass,omitempty"`
	InterfaceProtocol uint32                 `protobuf:"varint,3,opt,name=interfaceProtocol,proto3" json:"interfaceProtocol,omitempty"`
	unknownFields     protoimpl.UnknownFields
	sizeCache         protoimpl.SizeCache
}

func (x *USBInterface) Reset() {
	*x = USBInterface{}
	mi := &file_daemon_started_service_proto_msgTypes[69]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *USBInterface) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*USBInterface) ProtoMessage() {}

func (x *USBInterface) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[69]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use USBInterface.ProtoReflect.Descriptor instead.
func (*USBInterface) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{69}
}

func (x *USBInterface) GetInterfaceClass() uint32 {
	if x != nil {
		return x.InterfaceClass
	}
	return 0
}

func (x *USBInterface) GetInterfaceSubClass() uint32 {
	if x != nil {
		return x.InterfaceSubClass
	}
	return 0
}

func (x *USBInterface) GetInterfaceProtocol() uint32 {
	if x != nil {
		return x.InterfaceProtocol
	}
	return 0
}

type USBDeviceDetach struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	DeviceId      string                 `protobuf:"bytes,1,opt,name=deviceId,proto3" json:"deviceId,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *USBDeviceDetach) Reset() {
	*x = USBDeviceDetach{}
	mi := &file_daemon_started_service_proto_msgTypes[70]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *USBDeviceDetach) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*USBDeviceDetach) ProtoMessage() {}

func (x *USBDeviceDetach) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[70]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use USBDeviceDetach.ProtoReflect.Descriptor instead.
func (*USBDeviceDetach) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{70}
}

func (x *USBDeviceDetach) GetDeviceId() string {
	if x != nil {
		return x.DeviceId
	}
	return ""
}

type USBDeviceReady struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	DeviceId      string                 `protobuf:"bytes,1,opt,name=deviceId,proto3" json:"deviceId,omitempty"`
	BusId         string                 `protobuf:"bytes,2,opt,name=busId,proto3" json:"busId,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *USBDeviceReady) Reset() {
	*x = USBDeviceReady{}
	mi := &file_daemon_started_service_proto_msgTypes[71]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *USBDeviceReady) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*USBDeviceReady) ProtoMessage() {}

func (x *USBDeviceReady) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[71]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use USBDeviceReady.ProtoReflect.Descriptor instead.
func (*USBDeviceReady) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{71}
}

func (x *USBDeviceReady) GetDeviceId() string {
	if x != nil {
		return x.DeviceId
	}
	return ""
}

func (x *USBDeviceReady) GetBusId() string {
	if x != nil {
		return x.BusId
	}
	return ""
}

type USBURBRequest struct {
	state                protoimpl.MessageState `protogen:"open.v1"`
	DeviceId             string                 `protobuf:"bytes,1,opt,name=deviceId,proto3" json:"deviceId,omitempty"`
	Seq                  uint64                 `protobuf:"varint,2,opt,name=seq,proto3" json:"seq,omitempty"`
	Endpoint             uint32                 `protobuf:"varint,3,opt,name=endpoint,proto3" json:"endpoint,omitempty"`
	DirectionIn          bool                   `protobuf:"varint,4,opt,name=directionIn,proto3" json:"directionIn,omitempty"`
	TransferFlags        uint32                 `protobuf:"varint,5,opt,name=transferFlags,proto3" json:"transferFlags,omitempty"`
	Setup                []byte                 `protobuf:"bytes,6,opt,name=setup,proto3" json:"setup,omitempty"`
	TransferBufferLength uint32                 `protobuf:"varint,7,opt,name=transferBufferLength,proto3" json:"transferBufferLength,omitempty"`
	OutData              []byte                 `protobuf:"bytes,8,opt,name=outData,proto3" json:"outData,omitempty"`
	NumberOfPackets      int32                  `protobuf:"varint,9,opt,name=numberOfPackets,proto3" json:"numberOfPackets,omitempty"`
	StartFrame           int32                  `protobuf:"varint,10,opt,name=startFrame,proto3" json:"startFrame,omitempty"`
	Interval             int32                  `protobuf:"varint,11,opt,name=interval,proto3" json:"interval,omitempty"`
	IsoPackets           []*USBIsoPacket        `protobuf:"bytes,12,rep,name=isoPackets,proto3" json:"isoPackets,omitempty"`
	unknownFields        protoimpl.UnknownFields
	sizeCache            protoimpl.SizeCache
}

func (x *USBURBRequest) Reset() {
	*x = USBURBRequest{}
	mi := &file_daemon_started_service_proto_msgTypes[72]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *USBURBRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*USBURBRequest) ProtoMessage() {}

func (x *USBURBRequest) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[72]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use USBURBRequest.ProtoReflect.Descriptor instead.
func (*USBURBRequest) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{72}
}

func (x *USBURBRequest) GetDeviceId() string {
	if x != nil {
		return x.DeviceId
	}
	return ""
}

func (x *USBURBRequest) GetSeq() uint64 {
	if x != nil {
		return x.Seq
	}
	return 0
}

func (x *USBURBRequest) GetEndpoint() uint32 {
	if x != nil {
		return x.Endpoint
	}
	return 0
}

func (x *USBURBRequest) GetDirectionIn() bool {
	if x != nil {
		return x.DirectionIn
	}
	return false
}

func (x *USBURBRequest) GetTransferFlags() uint32 {
	if x != nil {
		return x.TransferFlags
	}
	return 0
}

func (x *USBURBRequest) GetSetup() []byte {
	if x != nil {
		return x.Setup
	}
	return nil
}

func (x *USBURBRequest) GetTransferBufferLength() uint32 {
	if x != nil {
		return x.TransferBufferLength
	}
	return 0
}

func (x *USBURBRequest) GetOutData() []byte {
	if x != nil {
		return x.OutData
	}
	return nil
}

func (x *USBURBRequest) GetNumberOfPackets() int32 {
	if x != nil {
		return x.NumberOfPackets
	}
	return 0
}

func (x *USBURBRequest) GetStartFrame() int32 {
	if x != nil {
		return x.StartFrame
	}
	return 0
}

func (x *USBURBRequest) GetInterval() int32 {
	if x != nil {
		return x.Interval
	}
	return 0
}

func (x *USBURBRequest) GetIsoPackets() []*USBIsoPacket {
	if x != nil {
		return x.IsoPackets
	}
	return nil
}

type USBURBResponse struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	DeviceId      string                 `protobuf:"bytes,1,opt,name=deviceId,proto3" json:"deviceId,omitempty"`
	Seq           uint64                 `protobuf:"varint,2,opt,name=seq,proto3" json:"seq,omitempty"`
	Status        int32                  `protobuf:"varint,3,opt,name=status,proto3" json:"status,omitempty"`
	ActualLength  int32                  `protobuf:"varint,4,opt,name=actualLength,proto3" json:"actualLength,omitempty"`
	InData        []byte                 `protobuf:"bytes,5,opt,name=inData,proto3" json:"inData,omitempty"`
	IsoPackets    []*USBIsoPacket        `protobuf:"bytes,6,rep,name=isoPackets,proto3" json:"isoPackets,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *USBURBResponse) Reset() {
	*x = USBURBResponse{}
	mi := &file_daemon_started_service_proto_msgTypes[73]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *USBURBResponse) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*USBURBResponse) ProtoMessage() {}

func (x *USBURBResponse) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[73]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use USBURBResponse.ProtoReflect.Descriptor instead.
func (*USBURBResponse) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{73}
}

func (x *USBURBResponse) GetDeviceId() string {
	if x != nil {
		return x.DeviceId
	}
	return ""
}

func (x *USBURBResponse) GetSeq() uint64 {
	if x != nil {
		return x.Seq
	}
	return 0
}

func (x *USBURBResponse) GetStatus() int32 {
	if x != nil {
		return x.Status
	}
	return 0
}

func (x *USBURBResponse) GetActualLength() int32 {
	if x != nil {
		return x.ActualLength
	}
	return 0
}

func (x *USBURBResponse) GetInData() []byte {
	if x != nil {
		return x.InData
	}
	return nil
}

func (x *USBURBResponse) GetIsoPackets() []*USBIsoPacket {
	if x != nil {
		return x.IsoPackets
	}
	return nil
}

type USBIsoPacket struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Offset        int32                  `protobuf:"varint,1,opt,name=offset,proto3" json:"offset,omitempty"`
	Length        int32                  `protobuf:"varint,2,opt,name=length,proto3" json:"length,omitempty"`
	ActualLength  int32                  `protobuf:"varint,3,opt,name=actualLength,proto3" json:"actualLength,omitempty"`
	Status        int32                  `protobuf:"varint,4,opt,name=status,proto3" json:"status,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *USBIsoPacket) Reset() {
	*x = USBIsoPacket{}
	mi := &file_daemon_started_service_proto_msgTypes[74]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *USBIsoPacket) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*USBIsoPacket) ProtoMessage() {}

func (x *USBIsoPacket) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[74]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use USBIsoPacket.ProtoReflect.Descriptor instead.
func (*USBIsoPacket) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{74}
}

func (x *USBIsoPacket) GetOffset() int32 {
	if x != nil {
		return x.Offset
	}
	return 0
}

func (x *USBIsoPacket) GetLength() int32 {
	if x != nil {
		return x.Length
	}
	return 0
}

func (x *USBIsoPacket) GetActualLength() int32 {
	if x != nil {
		return x.ActualLength
	}
	return 0
}

func (x *USBIsoPacket) GetStatus() int32 {
	if x != nil {
		return x.Status
	}
	return 0
}

type USBEndpointAbort struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	DeviceId      string                 `protobuf:"bytes,1,opt,name=deviceId,proto3" json:"deviceId,omitempty"`
	Endpoint      uint32                 `protobuf:"varint,2,opt,name=endpoint,proto3" json:"endpoint,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *USBEndpointAbort) Reset() {
	*x = USBEndpointAbort{}
	mi := &file_daemon_started_service_proto_msgTypes[75]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *USBEndpointAbort) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*USBEndpointAbort) ProtoMessage() {}

func (x *USBEndpointAbort) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[75]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use USBEndpointAbort.ProtoReflect.Descriptor instead.
func (*USBEndpointAbort) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{75}
}

func (x *USBEndpointAbort) GetDeviceId() string {
	if x != nil {
		return x.DeviceId
	}
	return ""
}

func (x *USBEndpointAbort) GetEndpoint() uint32 {
	if x != nil {
		return x.Endpoint
	}
	return 0
}

type USBError struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	DeviceId      string                 `protobuf:"bytes,1,opt,name=deviceId,proto3" json:"deviceId,omitempty"`
	Message       string                 `protobuf:"bytes,2,opt,name=message,proto3" json:"message,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *USBError) Reset() {
	*x = USBError{}
	mi := &file_daemon_started_service_proto_msgTypes[76]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *USBError) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*USBError) ProtoMessage() {}

func (x *USBError) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[76]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use USBError.ProtoReflect.Descriptor instead.
func (*USBError) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{76}
}

func (x *USBError) GetDeviceId() string {
	if x != nil {
		return x.DeviceId
	}
	return ""
}

func (x *USBError) GetMessage() string {
	if x != nil {
		return x.Message
	}
	return ""
}

type USBIPServerStatusUpdate struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Servers       []*USBIPServerStatus   `protobuf:"bytes,1,rep,name=servers,proto3" json:"servers,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *USBIPServerStatusUpdate) Reset() {
	*x = USBIPServerStatusUpdate{}
	mi := &file_daemon_started_service_proto_msgTypes[77]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *USBIPServerStatusUpdate) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*USBIPServerStatusUpdate) ProtoMessage() {}

func (x *USBIPServerStatusUpdate) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[77]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use USBIPServerStatusUpdate.ProtoReflect.Descriptor instead.
func (*USBIPServerStatusUpdate) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{77}
}

func (x *USBIPServerStatusUpdate) GetServers() []*USBIPServerStatus {
	if x != nil {
		return x.Servers
	}
	return nil
}

type USBIPServerStatus struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	ServerTag     string                 `protobuf:"bytes,1,opt,name=serverTag,proto3" json:"serverTag,omitempty"`
	Devices       []*USBSharedDevice     `protobuf:"bytes,2,rep,name=devices,proto3" json:"devices,omitempty"`
	ReadOnly      bool                   `protobuf:"varint,3,opt,name=readOnly,proto3" json:"readOnly,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *USBIPServerStatus) Reset() {
	*x = USBIPServerStatus{}
	mi := &file_daemon_started_service_proto_msgTypes[78]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *USBIPServerStatus) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*USBIPServerStatus) ProtoMessage() {}

func (x *USBIPServerStatus) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[78]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use USBIPServerStatus.ProtoReflect.Descriptor instead.
func (*USBIPServerStatus) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{78}
}

func (x *USBIPServerStatus) GetServerTag() string {
	if x != nil {
		return x.ServerTag
	}
	return ""
}

func (x *USBIPServerStatus) GetDevices() []*USBSharedDevice {
	if x != nil {
		return x.Devices
	}
	return nil
}

func (x *USBIPServerStatus) GetReadOnly() bool {
	if x != nil {
		return x.ReadOnly
	}
	return false
}

type USBSharedDevice struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Descriptor_   *USBDeviceDescriptor   `protobuf:"bytes,1,opt,name=descriptor,proto3" json:"descriptor,omitempty"`
	BusId         string                 `protobuf:"bytes,2,opt,name=busId,proto3" json:"busId,omitempty"`
	StableId      string                 `protobuf:"bytes,3,opt,name=stableId,proto3" json:"stableId,omitempty"`
	Backend       USBBackend             `protobuf:"varint,4,opt,name=backend,proto3,enum=daemon.USBBackend" json:"backend,omitempty"`
	State         USBDeviceState         `protobuf:"varint,5,opt,name=state,proto3,enum=daemon.USBDeviceState" json:"state,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *USBSharedDevice) Reset() {
	*x = USBSharedDevice{}
	mi := &file_daemon_started_service_proto_msgTypes[79]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *USBSharedDevice) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*USBSharedDevice) ProtoMessage() {}

func (x *USBSharedDevice) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[79]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use USBSharedDevice.ProtoReflect.Descriptor instead.
func (*USBSharedDevice) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{79}
}

func (x *USBSharedDevice) GetDescriptor_() *USBDeviceDescriptor {
	if x != nil {
		return x.Descriptor_
	}
	return nil
}

func (x *USBSharedDevice) GetBusId() string {
	if x != nil {
		return x.BusId
	}
	return ""
}

func (x *USBSharedDevice) GetStableId() string {
	if x != nil {
		return x.StableId
	}
	return ""
}

func (x *USBSharedDevice) GetBackend() USBBackend {
	if x != nil {
		return x.Backend
	}
	return USBBackend_USB_BACKEND_UNSPECIFIED
}

func (x *USBSharedDevice) GetState() USBDeviceState {
	if x != nil {
		return x.State
	}
	return USBDeviceState_USB_DEVICE_STATE_IDLE
}

type OpenConnectStatusUpdate struct {
	state         protoimpl.MessageState       `protogen:"open.v1"`
	Endpoints     []*OpenConnectEndpointStatus `protobuf:"bytes,1,rep,name=endpoints,proto3" json:"endpoints,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *OpenConnectStatusUpdate) Reset() {
	*x = OpenConnectStatusUpdate{}
	mi := &file_daemon_started_service_proto_msgTypes[80]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *OpenConnectStatusUpdate) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*OpenConnectStatusUpdate) ProtoMessage() {}

func (x *OpenConnectStatusUpdate) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[80]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use OpenConnectStatusUpdate.ProtoReflect.Descriptor instead.
func (*OpenConnectStatusUpdate) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{80}
}

func (x *OpenConnectStatusUpdate) GetEndpoints() []*OpenConnectEndpointStatus {
	if x != nil {
		return x.Endpoints
	}
	return nil
}

type OpenConnectEndpointStatus struct {
	state         protoimpl.MessageState    `protogen:"open.v1"`
	EndpointTag   string                    `protobuf:"bytes,1,opt,name=endpointTag,proto3" json:"endpointTag,omitempty"`
	State         string                    `protobuf:"bytes,2,opt,name=state,proto3" json:"state,omitempty"`
	StateText     string                    `protobuf:"bytes,3,opt,name=stateText,proto3" json:"stateText,omitempty"`
	AuthChallenge *OpenConnectAuthChallenge `protobuf:"bytes,4,opt,name=authChallenge,proto3" json:"authChallenge,omitempty"`
	Error         string                    `protobuf:"bytes,5,opt,name=error,proto3" json:"error,omitempty"`
	TunnelInfo    *OpenConnectTunnelInfo    `protobuf:"bytes,6,opt,name=tunnelInfo,proto3" json:"tunnelInfo,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *OpenConnectEndpointStatus) Reset() {
	*x = OpenConnectEndpointStatus{}
	mi := &file_daemon_started_service_proto_msgTypes[81]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *OpenConnectEndpointStatus) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*OpenConnectEndpointStatus) ProtoMessage() {}

func (x *OpenConnectEndpointStatus) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[81]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use OpenConnectEndpointStatus.ProtoReflect.Descriptor instead.
func (*OpenConnectEndpointStatus) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{81}
}

func (x *OpenConnectEndpointStatus) GetEndpointTag() string {
	if x != nil {
		return x.EndpointTag
	}
	return ""
}

func (x *OpenConnectEndpointStatus) GetState() string {
	if x != nil {
		return x.State
	}
	return ""
}

func (x *OpenConnectEndpointStatus) GetStateText() string {
	if x != nil {
		return x.StateText
	}
	return ""
}

func (x *OpenConnectEndpointStatus) GetAuthChallenge() *OpenConnectAuthChallenge {
	if x != nil {
		return x.AuthChallenge
	}
	return nil
}

func (x *OpenConnectEndpointStatus) GetError() string {
	if x != nil {
		return x.Error
	}
	return ""
}

func (x *OpenConnectEndpointStatus) GetTunnelInfo() *OpenConnectTunnelInfo {
	if x != nil {
		return x.TunnelInfo
	}
	return nil
}

type OpenConnectTunnelInfo struct {
	state          protoimpl.MessageState `protogen:"open.v1"`
	Server         string                 `protobuf:"bytes,1,opt,name=server,proto3" json:"server,omitempty"`
	Flavor         string                 `protobuf:"bytes,2,opt,name=flavor,proto3" json:"flavor,omitempty"`
	Transport      string                 `protobuf:"bytes,3,opt,name=transport,proto3" json:"transport,omitempty"`
	Ipv4           []string               `protobuf:"bytes,4,rep,name=ipv4,proto3" json:"ipv4,omitempty"`
	Ipv6           []string               `protobuf:"bytes,5,rep,name=ipv6,proto3" json:"ipv6,omitempty"`
	Dns            []string               `protobuf:"bytes,6,rep,name=dns,proto3" json:"dns,omitempty"`
	Mtu            uint32                 `protobuf:"varint,7,opt,name=mtu,proto3" json:"mtu,omitempty"`
	ConnectedSince int64                  `protobuf:"varint,8,opt,name=connectedSince,proto3" json:"connectedSince,omitempty"`
	unknownFields  protoimpl.UnknownFields
	sizeCache      protoimpl.SizeCache
}

func (x *OpenConnectTunnelInfo) Reset() {
	*x = OpenConnectTunnelInfo{}
	mi := &file_daemon_started_service_proto_msgTypes[82]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *OpenConnectTunnelInfo) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*OpenConnectTunnelInfo) ProtoMessage() {}

func (x *OpenConnectTunnelInfo) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[82]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use OpenConnectTunnelInfo.ProtoReflect.Descriptor instead.
func (*OpenConnectTunnelInfo) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{82}
}

func (x *OpenConnectTunnelInfo) GetServer() string {
	if x != nil {
		return x.Server
	}
	return ""
}

func (x *OpenConnectTunnelInfo) GetFlavor() string {
	if x != nil {
		return x.Flavor
	}
	return ""
}

func (x *OpenConnectTunnelInfo) GetTransport() string {
	if x != nil {
		return x.Transport
	}
	return ""
}

func (x *OpenConnectTunnelInfo) GetIpv4() []string {
	if x != nil {
		return x.Ipv4
	}
	return nil
}

func (x *OpenConnectTunnelInfo) GetIpv6() []string {
	if x != nil {
		return x.Ipv6
	}
	return nil
}

func (x *OpenConnectTunnelInfo) GetDns() []string {
	if x != nil {
		return x.Dns
	}
	return nil
}

func (x *OpenConnectTunnelInfo) GetMtu() uint32 {
	if x != nil {
		return x.Mtu
	}
	return 0
}

func (x *OpenConnectTunnelInfo) GetConnectedSince() int64 {
	if x != nil {
		return x.ConnectedSince
	}
	return 0
}

type OpenConnectAuthChallenge struct {
	state   protoimpl.MessageState `protogen:"open.v1"`
	Id      string                 `protobuf:"bytes,1,opt,name=id,proto3" json:"id,omitempty"`
	Banner  string                 `protobuf:"bytes,2,opt,name=banner,proto3" json:"banner,omitempty"`
	Message string                 `protobuf:"bytes,3,opt,name=message,proto3" json:"message,omitempty"`
	Error   string                 `protobuf:"bytes,4,opt,name=error,proto3" json:"error,omitempty"`
	// Types that are valid to be assigned to Challenge:
	//
	//	*OpenConnectAuthChallenge_Form
	//	*OpenConnectAuthChallenge_Browser
	Challenge     isOpenConnectAuthChallenge_Challenge `protobuf_oneof:"challenge"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *OpenConnectAuthChallenge) Reset() {
	*x = OpenConnectAuthChallenge{}
	mi := &file_daemon_started_service_proto_msgTypes[83]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *OpenConnectAuthChallenge) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*OpenConnectAuthChallenge) ProtoMessage() {}

func (x *OpenConnectAuthChallenge) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[83]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use OpenConnectAuthChallenge.ProtoReflect.Descriptor instead.
func (*OpenConnectAuthChallenge) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{83}
}

func (x *OpenConnectAuthChallenge) GetId() string {
	if x != nil {
		return x.Id
	}
	return ""
}

func (x *OpenConnectAuthChallenge) GetBanner() string {
	if x != nil {
		return x.Banner
	}
	return ""
}

func (x *OpenConnectAuthChallenge) GetMessage() string {
	if x != nil {
		return x.Message
	}
	return ""
}

func (x *OpenConnectAuthChallenge) GetError() string {
	if x != nil {
		return x.Error
	}
	return ""
}

func (x *OpenConnectAuthChallenge) GetChallenge() isOpenConnectAuthChallenge_Challenge {
	if x != nil {
		return x.Challenge
	}
	return nil
}

func (x *OpenConnectAuthChallenge) GetForm() *VPNAuthForm {
	if x != nil {
		if x, ok := x.Challenge.(*OpenConnectAuthChallenge_Form); ok {
			return x.Form
		}
	}
	return nil
}

func (x *OpenConnectAuthChallenge) GetBrowser() *OpenConnectBrowserRequest {
	if x != nil {
		if x, ok := x.Challenge.(*OpenConnectAuthChallenge_Browser); ok {
			return x.Browser
		}
	}
	return nil
}

type isOpenConnectAuthChallenge_Challenge interface {
	isOpenConnectAuthChallenge_Challenge()
}

type OpenConnectAuthChallenge_Form struct {
	Form *VPNAuthForm `protobuf:"bytes,5,opt,name=form,proto3,oneof"`
}

type OpenConnectAuthChallenge_Browser struct {
	Browser *OpenConnectBrowserRequest `protobuf:"bytes,6,opt,name=browser,proto3,oneof"`
}

func (*OpenConnectAuthChallenge_Form) isOpenConnectAuthChallenge_Challenge() {}

func (*OpenConnectAuthChallenge_Browser) isOpenConnectAuthChallenge_Challenge() {}

type OpenConnectBrowserRequest struct {
	state               protoimpl.MessageState `protogen:"open.v1"`
	Url                 string                 `protobuf:"bytes,1,opt,name=url,proto3" json:"url,omitempty"`
	FinalURL            string                 `protobuf:"bytes,2,opt,name=finalURL,proto3" json:"finalURL,omitempty"`
	CookieNames         []string               `protobuf:"bytes,3,rep,name=cookieNames,proto3" json:"cookieNames,omitempty"`
	HeaderNames         []string               `protobuf:"bytes,4,rep,name=headerNames,proto3" json:"headerNames,omitempty"`
	CallbackURLPrefixes []string               `protobuf:"bytes,5,rep,name=callbackURLPrefixes,proto3" json:"callbackURLPrefixes,omitempty"`
	EarlyCookieNames    []string               `protobuf:"bytes,6,rep,name=earlyCookieNames,proto3" json:"earlyCookieNames,omitempty"`
	CacheID             string                 `protobuf:"bytes,7,opt,name=cacheID,proto3" json:"cacheID,omitempty"`
	unknownFields       protoimpl.UnknownFields
	sizeCache           protoimpl.SizeCache
}

func (x *OpenConnectBrowserRequest) Reset() {
	*x = OpenConnectBrowserRequest{}
	mi := &file_daemon_started_service_proto_msgTypes[84]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *OpenConnectBrowserRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*OpenConnectBrowserRequest) ProtoMessage() {}

func (x *OpenConnectBrowserRequest) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[84]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use OpenConnectBrowserRequest.ProtoReflect.Descriptor instead.
func (*OpenConnectBrowserRequest) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{84}
}

func (x *OpenConnectBrowserRequest) GetUrl() string {
	if x != nil {
		return x.Url
	}
	return ""
}

func (x *OpenConnectBrowserRequest) GetFinalURL() string {
	if x != nil {
		return x.FinalURL
	}
	return ""
}

func (x *OpenConnectBrowserRequest) GetCookieNames() []string {
	if x != nil {
		return x.CookieNames
	}
	return nil
}

func (x *OpenConnectBrowserRequest) GetHeaderNames() []string {
	if x != nil {
		return x.HeaderNames
	}
	return nil
}

func (x *OpenConnectBrowserRequest) GetCallbackURLPrefixes() []string {
	if x != nil {
		return x.CallbackURLPrefixes
	}
	return nil
}

func (x *OpenConnectBrowserRequest) GetEarlyCookieNames() []string {
	if x != nil {
		return x.EarlyCookieNames
	}
	return nil
}

func (x *OpenConnectBrowserRequest) GetCacheID() string {
	if x != nil {
		return x.CacheID
	}
	return ""
}

type OpenVPNStatusUpdate struct {
	state         protoimpl.MessageState   `protogen:"open.v1"`
	Endpoints     []*OpenVPNEndpointStatus `protobuf:"bytes,1,rep,name=endpoints,proto3" json:"endpoints,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *OpenVPNStatusUpdate) Reset() {
	*x = OpenVPNStatusUpdate{}
	mi := &file_daemon_started_service_proto_msgTypes[85]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *OpenVPNStatusUpdate) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*OpenVPNStatusUpdate) ProtoMessage() {}

func (x *OpenVPNStatusUpdate) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[85]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use OpenVPNStatusUpdate.ProtoReflect.Descriptor instead.
func (*OpenVPNStatusUpdate) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{85}
}

func (x *OpenVPNStatusUpdate) GetEndpoints() []*OpenVPNEndpointStatus {
	if x != nil {
		return x.Endpoints
	}
	return nil
}

type OpenVPNEndpointStatus struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	EndpointTag   string                 `protobuf:"bytes,1,opt,name=endpointTag,proto3" json:"endpointTag,omitempty"`
	State         string                 `protobuf:"bytes,2,opt,name=state,proto3" json:"state,omitempty"`
	StateText     string                 `protobuf:"bytes,3,opt,name=stateText,proto3" json:"stateText,omitempty"`
	Challenge     *OpenVPNChallenge      `protobuf:"bytes,4,opt,name=challenge,proto3" json:"challenge,omitempty"`
	Error         string                 `protobuf:"bytes,5,opt,name=error,proto3" json:"error,omitempty"`
	TunnelInfo    *OpenVPNTunnelInfo     `protobuf:"bytes,6,opt,name=tunnelInfo,proto3" json:"tunnelInfo,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *OpenVPNEndpointStatus) Reset() {
	*x = OpenVPNEndpointStatus{}
	mi := &file_daemon_started_service_proto_msgTypes[86]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *OpenVPNEndpointStatus) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*OpenVPNEndpointStatus) ProtoMessage() {}

func (x *OpenVPNEndpointStatus) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[86]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use OpenVPNEndpointStatus.ProtoReflect.Descriptor instead.
func (*OpenVPNEndpointStatus) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{86}
}

func (x *OpenVPNEndpointStatus) GetEndpointTag() string {
	if x != nil {
		return x.EndpointTag
	}
	return ""
}

func (x *OpenVPNEndpointStatus) GetState() string {
	if x != nil {
		return x.State
	}
	return ""
}

func (x *OpenVPNEndpointStatus) GetStateText() string {
	if x != nil {
		return x.StateText
	}
	return ""
}

func (x *OpenVPNEndpointStatus) GetChallenge() *OpenVPNChallenge {
	if x != nil {
		return x.Challenge
	}
	return nil
}

func (x *OpenVPNEndpointStatus) GetError() string {
	if x != nil {
		return x.Error
	}
	return ""
}

func (x *OpenVPNEndpointStatus) GetTunnelInfo() *OpenVPNTunnelInfo {
	if x != nil {
		return x.TunnelInfo
	}
	return nil
}

type OpenVPNTunnelInfo struct {
	state          protoimpl.MessageState `protogen:"open.v1"`
	Server         string                 `protobuf:"bytes,1,opt,name=server,proto3" json:"server,omitempty"`
	Network        string                 `protobuf:"bytes,3,opt,name=network,proto3" json:"network,omitempty"`
	Ipv4           []string               `protobuf:"bytes,4,rep,name=ipv4,proto3" json:"ipv4,omitempty"`
	Ipv6           []string               `protobuf:"bytes,5,rep,name=ipv6,proto3" json:"ipv6,omitempty"`
	Dns            []string               `protobuf:"bytes,6,rep,name=dns,proto3" json:"dns,omitempty"`
	Mtu            uint32                 `protobuf:"varint,7,opt,name=mtu,proto3" json:"mtu,omitempty"`
	ConnectedSince int64                  `protobuf:"varint,8,opt,name=connectedSince,proto3" json:"connectedSince,omitempty"`
	Cipher         string                 `protobuf:"bytes,9,opt,name=cipher,proto3" json:"cipher,omitempty"`
	unknownFields  protoimpl.UnknownFields
	sizeCache      protoimpl.SizeCache
}

func (x *OpenVPNTunnelInfo) Reset() {
	*x = OpenVPNTunnelInfo{}
	mi := &file_daemon_started_service_proto_msgTypes[87]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *OpenVPNTunnelInfo) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*OpenVPNTunnelInfo) ProtoMessage() {}

func (x *OpenVPNTunnelInfo) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[87]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use OpenVPNTunnelInfo.ProtoReflect.Descriptor instead.
func (*OpenVPNTunnelInfo) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{87}
}

func (x *OpenVPNTunnelInfo) GetServer() string {
	if x != nil {
		return x.Server
	}
	return ""
}

func (x *OpenVPNTunnelInfo) GetNetwork() string {
	if x != nil {
		return x.Network
	}
	return ""
}

func (x *OpenVPNTunnelInfo) GetIpv4() []string {
	if x != nil {
		return x.Ipv4
	}
	return nil
}

func (x *OpenVPNTunnelInfo) GetIpv6() []string {
	if x != nil {
		return x.Ipv6
	}
	return nil
}

func (x *OpenVPNTunnelInfo) GetDns() []string {
	if x != nil {
		return x.Dns
	}
	return nil
}

func (x *OpenVPNTunnelInfo) GetMtu() uint32 {
	if x != nil {
		return x.Mtu
	}
	return 0
}

func (x *OpenVPNTunnelInfo) GetConnectedSince() int64 {
	if x != nil {
		return x.ConnectedSince
	}
	return 0
}

func (x *OpenVPNTunnelInfo) GetCipher() string {
	if x != nil {
		return x.Cipher
	}
	return ""
}

type OpenVPNChallenge struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Id            string                 `protobuf:"bytes,1,opt,name=id,proto3" json:"id,omitempty"`
	Kind          string                 `protobuf:"bytes,2,opt,name=kind,proto3" json:"kind,omitempty"`
	Username      string                 `protobuf:"bytes,3,opt,name=username,proto3" json:"username,omitempty"`
	Message       string                 `protobuf:"bytes,4,opt,name=message,proto3" json:"message,omitempty"`
	Url           string                 `protobuf:"bytes,5,opt,name=url,proto3" json:"url,omitempty"`
	SecretMessage string                 `protobuf:"bytes,6,opt,name=secretMessage,proto3" json:"secretMessage,omitempty"`
	Echo          bool                   `protobuf:"varint,7,opt,name=echo,proto3" json:"echo,omitempty"`
	PreviousError string                 `protobuf:"bytes,8,opt,name=previousError,proto3" json:"previousError,omitempty"`
	Deadline      int64                  `protobuf:"varint,9,opt,name=deadline,proto3" json:"deadline,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *OpenVPNChallenge) Reset() {
	*x = OpenVPNChallenge{}
	mi := &file_daemon_started_service_proto_msgTypes[88]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *OpenVPNChallenge) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*OpenVPNChallenge) ProtoMessage() {}

func (x *OpenVPNChallenge) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[88]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use OpenVPNChallenge.ProtoReflect.Descriptor instead.
func (*OpenVPNChallenge) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{88}
}

func (x *OpenVPNChallenge) GetId() string {
	if x != nil {
		return x.Id
	}
	return ""
}

func (x *OpenVPNChallenge) GetKind() string {
	if x != nil {
		return x.Kind
	}
	return ""
}

func (x *OpenVPNChallenge) GetUsername() string {
	if x != nil {
		return x.Username
	}
	return ""
}

func (x *OpenVPNChallenge) GetMessage() string {
	if x != nil {
		return x.Message
	}
	return ""
}

func (x *OpenVPNChallenge) GetUrl() string {
	if x != nil {
		return x.Url
	}
	return ""
}

func (x *OpenVPNChallenge) GetSecretMessage() string {
	if x != nil {
		return x.SecretMessage
	}
	return ""
}

func (x *OpenVPNChallenge) GetEcho() bool {
	if x != nil {
		return x.Echo
	}
	return false
}

func (x *OpenVPNChallenge) GetPreviousError() string {
	if x != nil {
		return x.PreviousError
	}
	return ""
}

func (x *OpenVPNChallenge) GetDeadline() int64 {
	if x != nil {
		return x.Deadline
	}
	return 0
}

type OpenVPNChallengeSubmission struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	EndpointTag   string                 `protobuf:"bytes,1,opt,name=endpointTag,proto3" json:"endpointTag,omitempty"`
	ChallengeID   string                 `protobuf:"bytes,2,opt,name=challengeID,proto3" json:"challengeID,omitempty"`
	Username      string                 `protobuf:"bytes,3,opt,name=username,proto3" json:"username,omitempty"`
	Password      string                 `protobuf:"bytes,4,opt,name=password,proto3" json:"password,omitempty"`
	Secret        string                 `protobuf:"bytes,5,opt,name=secret,proto3" json:"secret,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *OpenVPNChallengeSubmission) Reset() {
	*x = OpenVPNChallengeSubmission{}
	mi := &file_daemon_started_service_proto_msgTypes[89]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *OpenVPNChallengeSubmission) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*OpenVPNChallengeSubmission) ProtoMessage() {}

func (x *OpenVPNChallengeSubmission) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[89]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use OpenVPNChallengeSubmission.ProtoReflect.Descriptor instead.
func (*OpenVPNChallengeSubmission) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{89}
}

func (x *OpenVPNChallengeSubmission) GetEndpointTag() string {
	if x != nil {
		return x.EndpointTag
	}
	return ""
}

func (x *OpenVPNChallengeSubmission) GetChallengeID() string {
	if x != nil {
		return x.ChallengeID
	}
	return ""
}

func (x *OpenVPNChallengeSubmission) GetUsername() string {
	if x != nil {
		return x.Username
	}
	return ""
}

func (x *OpenVPNChallengeSubmission) GetPassword() string {
	if x != nil {
		return x.Password
	}
	return ""
}

func (x *OpenVPNChallengeSubmission) GetSecret() string {
	if x != nil {
		return x.Secret
	}
	return ""
}

type VPNStatusUpdate struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Endpoints     []*VPNEndpointStatus   `protobuf:"bytes,1,rep,name=endpoints,proto3" json:"endpoints,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *VPNStatusUpdate) Reset() {
	*x = VPNStatusUpdate{}
	mi := &file_daemon_started_service_proto_msgTypes[90]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *VPNStatusUpdate) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*VPNStatusUpdate) ProtoMessage() {}

func (x *VPNStatusUpdate) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[90]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use VPNStatusUpdate.ProtoReflect.Descriptor instead.
func (*VPNStatusUpdate) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{90}
}

func (x *VPNStatusUpdate) GetEndpoints() []*VPNEndpointStatus {
	if x != nil {
		return x.Endpoints
	}
	return nil
}

type VPNEndpointStatus struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	EndpointTag   string                 `protobuf:"bytes,1,opt,name=endpointTag,proto3" json:"endpointTag,omitempty"`
	EndpointType  string                 `protobuf:"bytes,2,opt,name=endpointType,proto3" json:"endpointType,omitempty"`
	ProtocolName  string                 `protobuf:"bytes,3,opt,name=protocolName,proto3" json:"protocolName,omitempty"`
	State         string                 `protobuf:"bytes,4,opt,name=state,proto3" json:"state,omitempty"`
	StateText     string                 `protobuf:"bytes,5,opt,name=stateText,proto3" json:"stateText,omitempty"`
	Error         string                 `protobuf:"bytes,6,opt,name=error,proto3" json:"error,omitempty"`
	LastError     string                 `protobuf:"bytes,7,opt,name=lastError,proto3" json:"lastError,omitempty"`
	TunnelInfo    *VPNTunnelInfo         `protobuf:"bytes,8,opt,name=tunnelInfo,proto3" json:"tunnelInfo,omitempty"`
	AuthChallenge *VPNAuthChallenge      `protobuf:"bytes,9,opt,name=authChallenge,proto3" json:"authChallenge,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *VPNEndpointStatus) Reset() {
	*x = VPNEndpointStatus{}
	mi := &file_daemon_started_service_proto_msgTypes[91]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *VPNEndpointStatus) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*VPNEndpointStatus) ProtoMessage() {}

func (x *VPNEndpointStatus) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[91]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use VPNEndpointStatus.ProtoReflect.Descriptor instead.
func (*VPNEndpointStatus) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{91}
}

func (x *VPNEndpointStatus) GetEndpointTag() string {
	if x != nil {
		return x.EndpointTag
	}
	return ""
}

func (x *VPNEndpointStatus) GetEndpointType() string {
	if x != nil {
		return x.EndpointType
	}
	return ""
}

func (x *VPNEndpointStatus) GetProtocolName() string {
	if x != nil {
		return x.ProtocolName
	}
	return ""
}

func (x *VPNEndpointStatus) GetState() string {
	if x != nil {
		return x.State
	}
	return ""
}

func (x *VPNEndpointStatus) GetStateText() string {
	if x != nil {
		return x.StateText
	}
	return ""
}

func (x *VPNEndpointStatus) GetError() string {
	if x != nil {
		return x.Error
	}
	return ""
}

func (x *VPNEndpointStatus) GetLastError() string {
	if x != nil {
		return x.LastError
	}
	return ""
}

func (x *VPNEndpointStatus) GetTunnelInfo() *VPNTunnelInfo {
	if x != nil {
		return x.TunnelInfo
	}
	return nil
}

func (x *VPNEndpointStatus) GetAuthChallenge() *VPNAuthChallenge {
	if x != nil {
		return x.AuthChallenge
	}
	return nil
}

type VPNTunnelInfo struct {
	state          protoimpl.MessageState `protogen:"open.v1"`
	Server         string                 `protobuf:"bytes,1,opt,name=server,proto3" json:"server,omitempty"`
	Transport      string                 `protobuf:"bytes,2,opt,name=transport,proto3" json:"transport,omitempty"`
	Network        string                 `protobuf:"bytes,3,opt,name=network,proto3" json:"network,omitempty"`
	Flavor         string                 `protobuf:"bytes,4,opt,name=flavor,proto3" json:"flavor,omitempty"`
	Cipher         string                 `protobuf:"bytes,5,opt,name=cipher,proto3" json:"cipher,omitempty"`
	AuthMethod     string                 `protobuf:"bytes,6,opt,name=authMethod,proto3" json:"authMethod,omitempty"`
	LocalAddress   string                 `protobuf:"bytes,7,opt,name=localAddress,proto3" json:"localAddress,omitempty"`
	RemoteAddress  string                 `protobuf:"bytes,8,opt,name=remoteAddress,proto3" json:"remoteAddress,omitempty"`
	Ipv4           []string               `protobuf:"bytes,9,rep,name=ipv4,proto3" json:"ipv4,omitempty"`
	Ipv6           []string               `protobuf:"bytes,10,rep,name=ipv6,proto3" json:"ipv6,omitempty"`
	Dns            []string               `protobuf:"bytes,11,rep,name=dns,proto3" json:"dns,omitempty"`
	Mtu            uint32                 `protobuf:"varint,12,opt,name=mtu,proto3" json:"mtu,omitempty"`
	ConnectedSince int64                  `protobuf:"varint,13,opt,name=connectedSince,proto3" json:"connectedSince,omitempty"`
	unknownFields  protoimpl.UnknownFields
	sizeCache      protoimpl.SizeCache
}

func (x *VPNTunnelInfo) Reset() {
	*x = VPNTunnelInfo{}
	mi := &file_daemon_started_service_proto_msgTypes[92]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *VPNTunnelInfo) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*VPNTunnelInfo) ProtoMessage() {}

func (x *VPNTunnelInfo) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[92]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use VPNTunnelInfo.ProtoReflect.Descriptor instead.
func (*VPNTunnelInfo) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{92}
}

func (x *VPNTunnelInfo) GetServer() string {
	if x != nil {
		return x.Server
	}
	return ""
}

func (x *VPNTunnelInfo) GetTransport() string {
	if x != nil {
		return x.Transport
	}
	return ""
}

func (x *VPNTunnelInfo) GetNetwork() string {
	if x != nil {
		return x.Network
	}
	return ""
}

func (x *VPNTunnelInfo) GetFlavor() string {
	if x != nil {
		return x.Flavor
	}
	return ""
}

func (x *VPNTunnelInfo) GetCipher() string {
	if x != nil {
		return x.Cipher
	}
	return ""
}

func (x *VPNTunnelInfo) GetAuthMethod() string {
	if x != nil {
		return x.AuthMethod
	}
	return ""
}

func (x *VPNTunnelInfo) GetLocalAddress() string {
	if x != nil {
		return x.LocalAddress
	}
	return ""
}

func (x *VPNTunnelInfo) GetRemoteAddress() string {
	if x != nil {
		return x.RemoteAddress
	}
	return ""
}

func (x *VPNTunnelInfo) GetIpv4() []string {
	if x != nil {
		return x.Ipv4
	}
	return nil
}

func (x *VPNTunnelInfo) GetIpv6() []string {
	if x != nil {
		return x.Ipv6
	}
	return nil
}

func (x *VPNTunnelInfo) GetDns() []string {
	if x != nil {
		return x.Dns
	}
	return nil
}

func (x *VPNTunnelInfo) GetMtu() uint32 {
	if x != nil {
		return x.Mtu
	}
	return 0
}

func (x *VPNTunnelInfo) GetConnectedSince() int64 {
	if x != nil {
		return x.ConnectedSince
	}
	return 0
}

type VPNAuthChallenge struct {
	state   protoimpl.MessageState `protogen:"open.v1"`
	Id      string                 `protobuf:"bytes,1,opt,name=id,proto3" json:"id,omitempty"`
	Banner  string                 `protobuf:"bytes,2,opt,name=banner,proto3" json:"banner,omitempty"`
	Message string                 `protobuf:"bytes,3,opt,name=message,proto3" json:"message,omitempty"`
	Error   string                 `protobuf:"bytes,4,opt,name=error,proto3" json:"error,omitempty"`
	// Types that are valid to be assigned to Challenge:
	//
	//	*VPNAuthChallenge_Form
	//	*VPNAuthChallenge_Browser
	//	*VPNAuthChallenge_Links
	Challenge isVPNAuthChallenge_Challenge `protobuf_oneof:"challenge"`
	// Deprecated: Marked as deprecated in daemon/started_service.proto.
	OpenURL       string `protobuf:"bytes,7,opt,name=openURL,proto3" json:"openURL,omitempty"`
	Deadline      int64  `protobuf:"varint,8,opt,name=deadline,proto3" json:"deadline,omitempty"`
	Username      string `protobuf:"bytes,9,opt,name=username,proto3" json:"username,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *VPNAuthChallenge) Reset() {
	*x = VPNAuthChallenge{}
	mi := &file_daemon_started_service_proto_msgTypes[93]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *VPNAuthChallenge) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*VPNAuthChallenge) ProtoMessage() {}

func (x *VPNAuthChallenge) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[93]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use VPNAuthChallenge.ProtoReflect.Descriptor instead.
func (*VPNAuthChallenge) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{93}
}

func (x *VPNAuthChallenge) GetId() string {
	if x != nil {
		return x.Id
	}
	return ""
}

func (x *VPNAuthChallenge) GetBanner() string {
	if x != nil {
		return x.Banner
	}
	return ""
}

func (x *VPNAuthChallenge) GetMessage() string {
	if x != nil {
		return x.Message
	}
	return ""
}

func (x *VPNAuthChallenge) GetError() string {
	if x != nil {
		return x.Error
	}
	return ""
}

func (x *VPNAuthChallenge) GetChallenge() isVPNAuthChallenge_Challenge {
	if x != nil {
		return x.Challenge
	}
	return nil
}

func (x *VPNAuthChallenge) GetForm() *VPNAuthForm {
	if x != nil {
		if x, ok := x.Challenge.(*VPNAuthChallenge_Form); ok {
			return x.Form
		}
	}
	return nil
}

func (x *VPNAuthChallenge) GetBrowser() *VPNBrowserRequest {
	if x != nil {
		if x, ok := x.Challenge.(*VPNAuthChallenge_Browser); ok {
			return x.Browser
		}
	}
	return nil
}

func (x *VPNAuthChallenge) GetLinks() *VPNAuthLinks {
	if x != nil {
		if x, ok := x.Challenge.(*VPNAuthChallenge_Links); ok {
			return x.Links
		}
	}
	return nil
}

// Deprecated: Marked as deprecated in daemon/started_service.proto.
func (x *VPNAuthChallenge) GetOpenURL() string {
	if x != nil {
		return x.OpenURL
	}
	return ""
}

func (x *VPNAuthChallenge) GetDeadline() int64 {
	if x != nil {
		return x.Deadline
	}
	return 0
}

func (x *VPNAuthChallenge) GetUsername() string {
	if x != nil {
		return x.Username
	}
	return ""
}

type isVPNAuthChallenge_Challenge interface {
	isVPNAuthChallenge_Challenge()
}

type VPNAuthChallenge_Form struct {
	Form *VPNAuthForm `protobuf:"bytes,5,opt,name=form,proto3,oneof"`
}

type VPNAuthChallenge_Browser struct {
	Browser *VPNBrowserRequest `protobuf:"bytes,6,opt,name=browser,proto3,oneof"`
}

type VPNAuthChallenge_Links struct {
	Links *VPNAuthLinks `protobuf:"bytes,13,opt,name=links,proto3,oneof"`
}

func (*VPNAuthChallenge_Form) isVPNAuthChallenge_Challenge() {}

func (*VPNAuthChallenge_Browser) isVPNAuthChallenge_Challenge() {}

func (*VPNAuthChallenge_Links) isVPNAuthChallenge_Challenge() {}

type VPNAuthLinks struct {
	state                protoimpl.MessageState `protogen:"open.v1"`
	Urls                 []*VPNAuthURL          `protobuf:"bytes,1,rep,name=urls,proto3" json:"urls,omitempty"`
	CanRequestDeviceCode bool                   `protobuf:"varint,2,opt,name=canRequestDeviceCode,proto3" json:"canRequestDeviceCode,omitempty"`
	unknownFields        protoimpl.UnknownFields
	sizeCache            protoimpl.SizeCache
}

func (x *VPNAuthLinks) Reset() {
	*x = VPNAuthLinks{}
	mi := &file_daemon_started_service_proto_msgTypes[94]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *VPNAuthLinks) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*VPNAuthLinks) ProtoMessage() {}

func (x *VPNAuthLinks) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[94]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use VPNAuthLinks.ProtoReflect.Descriptor instead.
func (*VPNAuthLinks) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{94}
}

func (x *VPNAuthLinks) GetUrls() []*VPNAuthURL {
	if x != nil {
		return x.Urls
	}
	return nil
}

func (x *VPNAuthLinks) GetCanRequestDeviceCode() bool {
	if x != nil {
		return x.CanRequestDeviceCode
	}
	return false
}

type VPNAuthURL struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Url           string                 `protobuf:"bytes,1,opt,name=url,proto3" json:"url,omitempty"`
	Local         bool                   `protobuf:"varint,2,opt,name=local,proto3" json:"local,omitempty"`
	Code          string                 `protobuf:"bytes,3,opt,name=code,proto3" json:"code,omitempty"`
	Deadline      int64                  `protobuf:"varint,4,opt,name=deadline,proto3" json:"deadline,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *VPNAuthURL) Reset() {
	*x = VPNAuthURL{}
	mi := &file_daemon_started_service_proto_msgTypes[95]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *VPNAuthURL) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*VPNAuthURL) ProtoMessage() {}

func (x *VPNAuthURL) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[95]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use VPNAuthURL.ProtoReflect.Descriptor instead.
func (*VPNAuthURL) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{95}
}

func (x *VPNAuthURL) GetUrl() string {
	if x != nil {
		return x.Url
	}
	return ""
}

func (x *VPNAuthURL) GetLocal() bool {
	if x != nil {
		return x.Local
	}
	return false
}

func (x *VPNAuthURL) GetCode() string {
	if x != nil {
		return x.Code
	}
	return ""
}

func (x *VPNAuthURL) GetDeadline() int64 {
	if x != nil {
		return x.Deadline
	}
	return 0
}

type VPNAuthForm struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Fields        []*VPNAuthFormField    `protobuf:"bytes,1,rep,name=fields,proto3" json:"fields,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *VPNAuthForm) Reset() {
	*x = VPNAuthForm{}
	mi := &file_daemon_started_service_proto_msgTypes[96]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *VPNAuthForm) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*VPNAuthForm) ProtoMessage() {}

func (x *VPNAuthForm) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[96]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use VPNAuthForm.ProtoReflect.Descriptor instead.
func (*VPNAuthForm) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{96}
}

func (x *VPNAuthForm) GetFields() []*VPNAuthFormField {
	if x != nil {
		return x.Fields
	}
	return nil
}

type VPNAuthFormField struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	SubmissionKey string                 `protobuf:"bytes,1,opt,name=submissionKey,proto3" json:"submissionKey,omitempty"`
	Name          string                 `protobuf:"bytes,2,opt,name=name,proto3" json:"name,omitempty"`
	Label         string                 `protobuf:"bytes,3,opt,name=label,proto3" json:"label,omitempty"`
	Kind          string                 `protobuf:"bytes,4,opt,name=kind,proto3" json:"kind,omitempty"`
	Value         string                 `protobuf:"bytes,5,opt,name=value,proto3" json:"value,omitempty"`
	Options       []*VPNAuthFormChoice   `protobuf:"bytes,6,rep,name=options,proto3" json:"options,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *VPNAuthFormField) Reset() {
	*x = VPNAuthFormField{}
	mi := &file_daemon_started_service_proto_msgTypes[97]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *VPNAuthFormField) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*VPNAuthFormField) ProtoMessage() {}

func (x *VPNAuthFormField) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[97]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use VPNAuthFormField.ProtoReflect.Descriptor instead.
func (*VPNAuthFormField) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{97}
}

func (x *VPNAuthFormField) GetSubmissionKey() string {
	if x != nil {
		return x.SubmissionKey
	}
	return ""
}

func (x *VPNAuthFormField) GetName() string {
	if x != nil {
		return x.Name
	}
	return ""
}

func (x *VPNAuthFormField) GetLabel() string {
	if x != nil {
		return x.Label
	}
	return ""
}

func (x *VPNAuthFormField) GetKind() string {
	if x != nil {
		return x.Kind
	}
	return ""
}

func (x *VPNAuthFormField) GetValue() string {
	if x != nil {
		return x.Value
	}
	return ""
}

func (x *VPNAuthFormField) GetOptions() []*VPNAuthFormChoice {
	if x != nil {
		return x.Options
	}
	return nil
}

type VPNAuthFormChoice struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Value         string                 `protobuf:"bytes,1,opt,name=value,proto3" json:"value,omitempty"`
	Label         string                 `protobuf:"bytes,2,opt,name=label,proto3" json:"label,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *VPNAuthFormChoice) Reset() {
	*x = VPNAuthFormChoice{}
	mi := &file_daemon_started_service_proto_msgTypes[98]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *VPNAuthFormChoice) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*VPNAuthFormChoice) ProtoMessage() {}

func (x *VPNAuthFormChoice) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[98]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use VPNAuthFormChoice.ProtoReflect.Descriptor instead.
func (*VPNAuthFormChoice) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{98}
}

func (x *VPNAuthFormChoice) GetValue() string {
	if x != nil {
		return x.Value
	}
	return ""
}

func (x *VPNAuthFormChoice) GetLabel() string {
	if x != nil {
		return x.Label
	}
	return ""
}

type VPNBrowserRequest struct {
	state     protoimpl.MessageState `protogen:"open.v1"`
	Url       string                 `protobuf:"bytes,1,opt,name=url,proto3" json:"url,omitempty"`
	StorageID string                 `protobuf:"bytes,2,opt,name=storageID,proto3" json:"storageID,omitempty"`
	// Types that are valid to be assigned to Mode:
	//
	//	*VPNBrowserRequest_Callback
	//	*VPNBrowserRequest_Cookies
	//	*VPNBrowserRequest_Headers
	Mode          isVPNBrowserRequest_Mode `protobuf_oneof:"mode"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *VPNBrowserRequest) Reset() {
	*x = VPNBrowserRequest{}
	mi := &file_daemon_started_service_proto_msgTypes[99]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *VPNBrowserRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*VPNBrowserRequest) ProtoMessage() {}

func (x *VPNBrowserRequest) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[99]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use VPNBrowserRequest.ProtoReflect.Descriptor instead.
func (*VPNBrowserRequest) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{99}
}

func (x *VPNBrowserRequest) GetUrl() string {
	if x != nil {
		return x.Url
	}
	return ""
}

func (x *VPNBrowserRequest) GetStorageID() string {
	if x != nil {
		return x.StorageID
	}
	return ""
}

func (x *VPNBrowserRequest) GetMode() isVPNBrowserRequest_Mode {
	if x != nil {
		return x.Mode
	}
	return nil
}

func (x *VPNBrowserRequest) GetCallback() *VPNBrowserCallback {
	if x != nil {
		if x, ok := x.Mode.(*VPNBrowserRequest_Callback); ok {
			return x.Callback
		}
	}
	return nil
}

func (x *VPNBrowserRequest) GetCookies() *VPNBrowserCookies {
	if x != nil {
		if x, ok := x.Mode.(*VPNBrowserRequest_Cookies); ok {
			return x.Cookies
		}
	}
	return nil
}

func (x *VPNBrowserRequest) GetHeaders() *VPNBrowserHeaders {
	if x != nil {
		if x, ok := x.Mode.(*VPNBrowserRequest_Headers); ok {
			return x.Headers
		}
	}
	return nil
}

type isVPNBrowserRequest_Mode interface {
	isVPNBrowserRequest_Mode()
}

type VPNBrowserRequest_Callback struct {
	Callback *VPNBrowserCallback `protobuf:"bytes,3,opt,name=callback,proto3,oneof"`
}

type VPNBrowserRequest_Cookies struct {
	Cookies *VPNBrowserCookies `protobuf:"bytes,4,opt,name=cookies,proto3,oneof"`
}

type VPNBrowserRequest_Headers struct {
	Headers *VPNBrowserHeaders `protobuf:"bytes,5,opt,name=headers,proto3,oneof"`
}

func (*VPNBrowserRequest_Callback) isVPNBrowserRequest_Mode() {}

func (*VPNBrowserRequest_Cookies) isVPNBrowserRequest_Mode() {}

func (*VPNBrowserRequest_Headers) isVPNBrowserRequest_Mode() {}

type VPNBrowserCallback struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Prefixes      []string               `protobuf:"bytes,1,rep,name=prefixes,proto3" json:"prefixes,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *VPNBrowserCallback) Reset() {
	*x = VPNBrowserCallback{}
	mi := &file_daemon_started_service_proto_msgTypes[100]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *VPNBrowserCallback) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*VPNBrowserCallback) ProtoMessage() {}

func (x *VPNBrowserCallback) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[100]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use VPNBrowserCallback.ProtoReflect.Descriptor instead.
func (*VPNBrowserCallback) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{100}
}

func (x *VPNBrowserCallback) GetPrefixes() []string {
	if x != nil {
		return x.Prefixes
	}
	return nil
}

type VPNBrowserCookies struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	FinalURL      string                 `protobuf:"bytes,1,opt,name=finalURL,proto3" json:"finalURL,omitempty"`
	Names         []string               `protobuf:"bytes,2,rep,name=names,proto3" json:"names,omitempty"`
	EarlyNames    []string               `protobuf:"bytes,3,rep,name=earlyNames,proto3" json:"earlyNames,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *VPNBrowserCookies) Reset() {
	*x = VPNBrowserCookies{}
	mi := &file_daemon_started_service_proto_msgTypes[101]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *VPNBrowserCookies) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*VPNBrowserCookies) ProtoMessage() {}

func (x *VPNBrowserCookies) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[101]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use VPNBrowserCookies.ProtoReflect.Descriptor instead.
func (*VPNBrowserCookies) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{101}
}

func (x *VPNBrowserCookies) GetFinalURL() string {
	if x != nil {
		return x.FinalURL
	}
	return ""
}

func (x *VPNBrowserCookies) GetNames() []string {
	if x != nil {
		return x.Names
	}
	return nil
}

func (x *VPNBrowserCookies) GetEarlyNames() []string {
	if x != nil {
		return x.EarlyNames
	}
	return nil
}

type VPNBrowserHeaders struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Required      []string               `protobuf:"bytes,1,rep,name=required,proto3" json:"required,omitempty"`
	Alternatives  []string               `protobuf:"bytes,2,rep,name=alternatives,proto3" json:"alternatives,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *VPNBrowserHeaders) Reset() {
	*x = VPNBrowserHeaders{}
	mi := &file_daemon_started_service_proto_msgTypes[102]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *VPNBrowserHeaders) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*VPNBrowserHeaders) ProtoMessage() {}

func (x *VPNBrowserHeaders) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[102]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use VPNBrowserHeaders.ProtoReflect.Descriptor instead.
func (*VPNBrowserHeaders) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{102}
}

func (x *VPNBrowserHeaders) GetRequired() []string {
	if x != nil {
		return x.Required
	}
	return nil
}

func (x *VPNBrowserHeaders) GetAlternatives() []string {
	if x != nil {
		return x.Alternatives
	}
	return nil
}

type VPNBrowserCookie struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Name          string                 `protobuf:"bytes,1,opt,name=name,proto3" json:"name,omitempty"`
	Value         string                 `protobuf:"bytes,2,opt,name=value,proto3" json:"value,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *VPNBrowserCookie) Reset() {
	*x = VPNBrowserCookie{}
	mi := &file_daemon_started_service_proto_msgTypes[103]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *VPNBrowserCookie) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*VPNBrowserCookie) ProtoMessage() {}

func (x *VPNBrowserCookie) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[103]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use VPNBrowserCookie.ProtoReflect.Descriptor instead.
func (*VPNBrowserCookie) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{103}
}

func (x *VPNBrowserCookie) GetName() string {
	if x != nil {
		return x.Name
	}
	return ""
}

func (x *VPNBrowserCookie) GetValue() string {
	if x != nil {
		return x.Value
	}
	return ""
}

type VPNBrowserHeader struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Name          string                 `protobuf:"bytes,1,opt,name=name,proto3" json:"name,omitempty"`
	Values        []string               `protobuf:"bytes,2,rep,name=values,proto3" json:"values,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *VPNBrowserHeader) Reset() {
	*x = VPNBrowserHeader{}
	mi := &file_daemon_started_service_proto_msgTypes[104]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *VPNBrowserHeader) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*VPNBrowserHeader) ProtoMessage() {}

func (x *VPNBrowserHeader) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[104]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use VPNBrowserHeader.ProtoReflect.Descriptor instead.
func (*VPNBrowserHeader) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{104}
}

func (x *VPNBrowserHeader) GetName() string {
	if x != nil {
		return x.Name
	}
	return ""
}

func (x *VPNBrowserHeader) GetValues() []string {
	if x != nil {
		return x.Values
	}
	return nil
}

type VPNAuthFormResponse struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Values        map[string]string      `protobuf:"bytes,1,rep,name=values,proto3" json:"values,omitempty" protobuf_key:"bytes,1,opt,name=key" protobuf_val:"bytes,2,opt,name=value"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *VPNAuthFormResponse) Reset() {
	*x = VPNAuthFormResponse{}
	mi := &file_daemon_started_service_proto_msgTypes[105]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *VPNAuthFormResponse) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*VPNAuthFormResponse) ProtoMessage() {}

func (x *VPNAuthFormResponse) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[105]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use VPNAuthFormResponse.ProtoReflect.Descriptor instead.
func (*VPNAuthFormResponse) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{105}
}

func (x *VPNAuthFormResponse) GetValues() map[string]string {
	if x != nil {
		return x.Values
	}
	return nil
}

type VPNBrowserResult struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	FinalURL      string                 `protobuf:"bytes,1,opt,name=finalURL,proto3" json:"finalURL,omitempty"`
	Cookies       []*VPNBrowserCookie    `protobuf:"bytes,2,rep,name=cookies,proto3" json:"cookies,omitempty"`
	Headers       []*VPNBrowserHeader    `protobuf:"bytes,3,rep,name=headers,proto3" json:"headers,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *VPNBrowserResult) Reset() {
	*x = VPNBrowserResult{}
	mi := &file_daemon_started_service_proto_msgTypes[106]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *VPNBrowserResult) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*VPNBrowserResult) ProtoMessage() {}

func (x *VPNBrowserResult) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[106]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use VPNBrowserResult.ProtoReflect.Descriptor instead.
func (*VPNBrowserResult) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{106}
}

func (x *VPNBrowserResult) GetFinalURL() string {
	if x != nil {
		return x.FinalURL
	}
	return ""
}

func (x *VPNBrowserResult) GetCookies() []*VPNBrowserCookie {
	if x != nil {
		return x.Cookies
	}
	return nil
}

func (x *VPNBrowserResult) GetHeaders() []*VPNBrowserHeader {
	if x != nil {
		return x.Headers
	}
	return nil
}

type VPNAuthResponseSubmission struct {
	state       protoimpl.MessageState `protogen:"open.v1"`
	EndpointTag string                 `protobuf:"bytes,1,opt,name=endpointTag,proto3" json:"endpointTag,omitempty"`
	ChallengeID string                 `protobuf:"bytes,2,opt,name=challengeID,proto3" json:"challengeID,omitempty"`
	// Types that are valid to be assigned to Response:
	//
	//	*VPNAuthResponseSubmission_Form
	//	*VPNAuthResponseSubmission_Browser
	Response      isVPNAuthResponseSubmission_Response `protobuf_oneof:"response"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *VPNAuthResponseSubmission) Reset() {
	*x = VPNAuthResponseSubmission{}
	mi := &file_daemon_started_service_proto_msgTypes[107]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *VPNAuthResponseSubmission) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*VPNAuthResponseSubmission) ProtoMessage() {}

func (x *VPNAuthResponseSubmission) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[107]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use VPNAuthResponseSubmission.ProtoReflect.Descriptor instead.
func (*VPNAuthResponseSubmission) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{107}
}

func (x *VPNAuthResponseSubmission) GetEndpointTag() string {
	if x != nil {
		return x.EndpointTag
	}
	return ""
}

func (x *VPNAuthResponseSubmission) GetChallengeID() string {
	if x != nil {
		return x.ChallengeID
	}
	return ""
}

func (x *VPNAuthResponseSubmission) GetResponse() isVPNAuthResponseSubmission_Response {
	if x != nil {
		return x.Response
	}
	return nil
}

func (x *VPNAuthResponseSubmission) GetForm() *VPNAuthFormResponse {
	if x != nil {
		if x, ok := x.Response.(*VPNAuthResponseSubmission_Form); ok {
			return x.Form
		}
	}
	return nil
}

func (x *VPNAuthResponseSubmission) GetBrowser() *VPNBrowserResult {
	if x != nil {
		if x, ok := x.Response.(*VPNAuthResponseSubmission_Browser); ok {
			return x.Browser
		}
	}
	return nil
}

type isVPNAuthResponseSubmission_Response interface {
	isVPNAuthResponseSubmission_Response()
}

type VPNAuthResponseSubmission_Form struct {
	Form *VPNAuthFormResponse `protobuf:"bytes,3,opt,name=form,proto3,oneof"`
}

type VPNAuthResponseSubmission_Browser struct {
	Browser *VPNBrowserResult `protobuf:"bytes,4,opt,name=browser,proto3,oneof"`
}

func (*VPNAuthResponseSubmission_Form) isVPNAuthResponseSubmission_Response() {}

func (*VPNAuthResponseSubmission_Browser) isVPNAuthResponseSubmission_Response() {}

type VPNAuthTarget struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	EndpointTag   string                 `protobuf:"bytes,1,opt,name=endpointTag,proto3" json:"endpointTag,omitempty"`
	ChallengeID   string                 `protobuf:"bytes,2,opt,name=challengeID,proto3" json:"challengeID,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *VPNAuthTarget) Reset() {
	*x = VPNAuthTarget{}
	mi := &file_daemon_started_service_proto_msgTypes[108]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *VPNAuthTarget) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*VPNAuthTarget) ProtoMessage() {}

func (x *VPNAuthTarget) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[108]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use VPNAuthTarget.ProtoReflect.Descriptor instead.
func (*VPNAuthTarget) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{108}
}

func (x *VPNAuthTarget) GetEndpointTag() string {
	if x != nil {
		return x.EndpointTag
	}
	return ""
}

func (x *VPNAuthTarget) GetChallengeID() string {
	if x != nil {
		return x.ChallengeID
	}
	return ""
}

type NotificationEvent struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// Types that are valid to be assigned to Event:
	//
	//	*NotificationEvent_Send
	//	*NotificationEvent_Cancel
	Event         isNotificationEvent_Event `protobuf_oneof:"event"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *NotificationEvent) Reset() {
	*x = NotificationEvent{}
	mi := &file_daemon_started_service_proto_msgTypes[109]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *NotificationEvent) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*NotificationEvent) ProtoMessage() {}

func (x *NotificationEvent) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[109]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use NotificationEvent.ProtoReflect.Descriptor instead.
func (*NotificationEvent) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{109}
}

func (x *NotificationEvent) GetEvent() isNotificationEvent_Event {
	if x != nil {
		return x.Event
	}
	return nil
}

func (x *NotificationEvent) GetSend() *Notification {
	if x != nil {
		if x, ok := x.Event.(*NotificationEvent_Send); ok {
			return x.Send
		}
	}
	return nil
}

func (x *NotificationEvent) GetCancel() *NotificationCancel {
	if x != nil {
		if x, ok := x.Event.(*NotificationEvent_Cancel); ok {
			return x.Cancel
		}
	}
	return nil
}

type isNotificationEvent_Event interface {
	isNotificationEvent_Event()
}

type NotificationEvent_Send struct {
	Send *Notification `protobuf:"bytes,1,opt,name=send,proto3,oneof"`
}

type NotificationEvent_Cancel struct {
	Cancel *NotificationCancel `protobuf:"bytes,2,opt,name=cancel,proto3,oneof"`
}

func (*NotificationEvent_Send) isNotificationEvent_Event() {}

func (*NotificationEvent_Cancel) isNotificationEvent_Event() {}

type Notification struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Identifier    string                 `protobuf:"bytes,1,opt,name=identifier,proto3" json:"identifier,omitempty"`
	TypeName      string                 `protobuf:"bytes,2,opt,name=typeName,proto3" json:"typeName,omitempty"`
	TypeID        int32                  `protobuf:"varint,3,opt,name=typeID,proto3" json:"typeID,omitempty"`
	Title         string                 `protobuf:"bytes,4,opt,name=title,proto3" json:"title,omitempty"`
	Subtitle      string                 `protobuf:"bytes,5,opt,name=subtitle,proto3" json:"subtitle,omitempty"`
	Body          string                 `protobuf:"bytes,6,opt,name=body,proto3" json:"body,omitempty"`
	OpenURL       string                 `protobuf:"bytes,7,opt,name=openURL,proto3" json:"openURL,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *Notification) Reset() {
	*x = Notification{}
	mi := &file_daemon_started_service_proto_msgTypes[110]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *Notification) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*Notification) ProtoMessage() {}

func (x *Notification) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[110]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use Notification.ProtoReflect.Descriptor instead.
func (*Notification) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{110}
}

func (x *Notification) GetIdentifier() string {
	if x != nil {
		return x.Identifier
	}
	return ""
}

func (x *Notification) GetTypeName() string {
	if x != nil {
		return x.TypeName
	}
	return ""
}

func (x *Notification) GetTypeID() int32 {
	if x != nil {
		return x.TypeID
	}
	return 0
}

func (x *Notification) GetTitle() string {
	if x != nil {
		return x.Title
	}
	return ""
}

func (x *Notification) GetSubtitle() string {
	if x != nil {
		return x.Subtitle
	}
	return ""
}

func (x *Notification) GetBody() string {
	if x != nil {
		return x.Body
	}
	return ""
}

func (x *Notification) GetOpenURL() string {
	if x != nil {
		return x.OpenURL
	}
	return ""
}

type NotificationCancel struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Identifier    string                 `protobuf:"bytes,1,opt,name=identifier,proto3" json:"identifier,omitempty"`
	TypeID        int32                  `protobuf:"varint,2,opt,name=typeID,proto3" json:"typeID,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *NotificationCancel) Reset() {
	*x = NotificationCancel{}
	mi := &file_daemon_started_service_proto_msgTypes[111]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *NotificationCancel) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*NotificationCancel) ProtoMessage() {}

func (x *NotificationCancel) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[111]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use NotificationCancel.ProtoReflect.Descriptor instead.
func (*NotificationCancel) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{111}
}

func (x *NotificationCancel) GetIdentifier() string {
	if x != nil {
		return x.Identifier
	}
	return ""
}

func (x *NotificationCancel) GetTypeID() int32 {
	if x != nil {
		return x.TypeID
	}
	return 0
}

type URLTestOutboundRequest struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	OutboundTag   string                 `protobuf:"bytes,1,opt,name=outboundTag,proto3" json:"outboundTag,omitempty"`
	Link          string                 `protobuf:"bytes,2,opt,name=link,proto3" json:"link,omitempty"`
	Timeout       uint32                 `protobuf:"varint,3,opt,name=timeout,proto3" json:"timeout,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *URLTestOutboundRequest) Reset() {
	*x = URLTestOutboundRequest{}
	mi := &file_daemon_started_service_proto_msgTypes[112]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *URLTestOutboundRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*URLTestOutboundRequest) ProtoMessage() {}

func (x *URLTestOutboundRequest) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[112]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use URLTestOutboundRequest.ProtoReflect.Descriptor instead.
func (*URLTestOutboundRequest) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{112}
}

func (x *URLTestOutboundRequest) GetOutboundTag() string {
	if x != nil {
		return x.OutboundTag
	}
	return ""
}

func (x *URLTestOutboundRequest) GetLink() string {
	if x != nil {
		return x.Link
	}
	return ""
}

func (x *URLTestOutboundRequest) GetTimeout() uint32 {
	if x != nil {
		return x.Timeout
	}
	return 0
}

type URLTestOutboundResponse struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Delay         uint32                 `protobuf:"varint,1,opt,name=delay,proto3" json:"delay,omitempty"`
	Error         string                 `protobuf:"bytes,2,opt,name=error,proto3" json:"error,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *URLTestOutboundResponse) Reset() {
	*x = URLTestOutboundResponse{}
	mi := &file_daemon_started_service_proto_msgTypes[113]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *URLTestOutboundResponse) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*URLTestOutboundResponse) ProtoMessage() {}

func (x *URLTestOutboundResponse) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[113]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use URLTestOutboundResponse.ProtoReflect.Descriptor instead.
func (*URLTestOutboundResponse) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{113}
}

func (x *URLTestOutboundResponse) GetDelay() uint32 {
	if x != nil {
		return x.Delay
	}
	return 0
}

func (x *URLTestOutboundResponse) GetError() string {
	if x != nil {
		return x.Error
	}
	return ""
}

// SPEC 058 — diagnostic HTTP probe through a single node. Unlike URLTestOutbound
// (which reports only a delay) this returns the response body, so the client can
// answer "which exit IP / geo / warp state does THIS node give me".
type HttpHeaderPair struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Key           string                 `protobuf:"bytes,1,opt,name=key,proto3" json:"key,omitempty"`
	Value         string                 `protobuf:"bytes,2,opt,name=value,proto3" json:"value,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *HttpHeaderPair) Reset() {
	*x = HttpHeaderPair{}
	mi := &file_daemon_started_service_proto_msgTypes[114]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *HttpHeaderPair) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*HttpHeaderPair) ProtoMessage() {}

func (x *HttpHeaderPair) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[114]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use HttpHeaderPair.ProtoReflect.Descriptor instead.
func (*HttpHeaderPair) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{114}
}

func (x *HttpHeaderPair) GetKey() string {
	if x != nil {
		return x.Key
	}
	return ""
}

func (x *HttpHeaderPair) GetValue() string {
	if x != nil {
		return x.Value
	}
	return ""
}

type GetURLViaOutboundRequest struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	OutboundTag   string                 `protobuf:"bytes,1,opt,name=outboundTag,proto3" json:"outboundTag,omitempty"`
	Link          string                 `protobuf:"bytes,2,opt,name=link,proto3" json:"link,omitempty"`
	Timeout       uint32                 `protobuf:"varint,3,opt,name=timeout,proto3" json:"timeout,omitempty"`
	MaxBytes      uint32                 `protobuf:"varint,4,opt,name=maxBytes,proto3" json:"maxBytes,omitempty"`
	Headers       []*HttpHeaderPair      `protobuf:"bytes,5,rep,name=headers,proto3" json:"headers,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *GetURLViaOutboundRequest) Reset() {
	*x = GetURLViaOutboundRequest{}
	mi := &file_daemon_started_service_proto_msgTypes[115]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *GetURLViaOutboundRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*GetURLViaOutboundRequest) ProtoMessage() {}

func (x *GetURLViaOutboundRequest) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[115]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use GetURLViaOutboundRequest.ProtoReflect.Descriptor instead.
func (*GetURLViaOutboundRequest) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{115}
}

func (x *GetURLViaOutboundRequest) GetOutboundTag() string {
	if x != nil {
		return x.OutboundTag
	}
	return ""
}

func (x *GetURLViaOutboundRequest) GetLink() string {
	if x != nil {
		return x.Link
	}
	return ""
}

func (x *GetURLViaOutboundRequest) GetTimeout() uint32 {
	if x != nil {
		return x.Timeout
	}
	return 0
}

func (x *GetURLViaOutboundRequest) GetMaxBytes() uint32 {
	if x != nil {
		return x.MaxBytes
	}
	return 0
}

func (x *GetURLViaOutboundRequest) GetHeaders() []*HttpHeaderPair {
	if x != nil {
		return x.Headers
	}
	return nil
}

type GetURLViaOutboundResponse struct {
	state       protoimpl.MessageState `protogen:"open.v1"`
	HttpStatus  uint32                 `protobuf:"varint,1,opt,name=httpStatus,proto3" json:"httpStatus,omitempty"`
	Body        []byte                 `protobuf:"bytes,2,opt,name=body,proto3" json:"body,omitempty"` // bytes, not string: an arbitrary endpoint is not guaranteed valid UTF-8
	Truncated   bool                   `protobuf:"varint,3,opt,name=truncated,proto3" json:"truncated,omitempty"`
	ContentType string                 `protobuf:"bytes,4,opt,name=contentType,proto3" json:"contentType,omitempty"`
	RemoteAddr  string                 `protobuf:"bytes,5,opt,name=remoteAddr,proto3" json:"remoteAddr,omitempty"`
	ElapsedMs   uint32                 `protobuf:"varint,6,opt,name=elapsedMs,proto3" json:"elapsedMs,omitempty"`
	Error       string                 `protobuf:"bytes,7,opt,name=error,proto3" json:"error,omitempty"`
	// SPEC 058 §2.4 — headers of the final response and the redirect chain that led
	// to it. One 16 KiB budget covers all headers; hop headers go first when it runs out.
	ResponseHeaders  []*HttpHeaderPair `protobuf:"bytes,8,rep,name=responseHeaders,proto3" json:"responseHeaders,omitempty"`
	HeadersTruncated bool              `protobuf:"varint,9,opt,name=headersTruncated,proto3" json:"headersTruncated,omitempty"`
	Redirects        []*GetURLRedirect `protobuf:"bytes,10,rep,name=redirects,proto3" json:"redirects,omitempty"`
	unknownFields    protoimpl.UnknownFields
	sizeCache        protoimpl.SizeCache
}

func (x *GetURLViaOutboundResponse) Reset() {
	*x = GetURLViaOutboundResponse{}
	mi := &file_daemon_started_service_proto_msgTypes[116]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *GetURLViaOutboundResponse) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*GetURLViaOutboundResponse) ProtoMessage() {}

func (x *GetURLViaOutboundResponse) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[116]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use GetURLViaOutboundResponse.ProtoReflect.Descriptor instead.
func (*GetURLViaOutboundResponse) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{116}
}

func (x *GetURLViaOutboundResponse) GetHttpStatus() uint32 {
	if x != nil {
		return x.HttpStatus
	}
	return 0
}

func (x *GetURLViaOutboundResponse) GetBody() []byte {
	if x != nil {
		return x.Body
	}
	return nil
}

func (x *GetURLViaOutboundResponse) GetTruncated() bool {
	if x != nil {
		return x.Truncated
	}
	return false
}

func (x *GetURLViaOutboundResponse) GetContentType() string {
	if x != nil {
		return x.ContentType
	}
	return ""
}

func (x *GetURLViaOutboundResponse) GetRemoteAddr() string {
	if x != nil {
		return x.RemoteAddr
	}
	return ""
}

func (x *GetURLViaOutboundResponse) GetElapsedMs() uint32 {
	if x != nil {
		return x.ElapsedMs
	}
	return 0
}

func (x *GetURLViaOutboundResponse) GetError() string {
	if x != nil {
		return x.Error
	}
	return ""
}

func (x *GetURLViaOutboundResponse) GetResponseHeaders() []*HttpHeaderPair {
	if x != nil {
		return x.ResponseHeaders
	}
	return nil
}

func (x *GetURLViaOutboundResponse) GetHeadersTruncated() bool {
	if x != nil {
		return x.HeadersTruncated
	}
	return false
}

func (x *GetURLViaOutboundResponse) GetRedirects() []*GetURLRedirect {
	if x != nil {
		return x.Redirects
	}
	return nil
}

type GetURLRedirect struct {
	state           protoimpl.MessageState `protogen:"open.v1"`
	Link            string                 `protobuf:"bytes,1,opt,name=link,proto3" json:"link,omitempty"`
	HttpStatus      uint32                 `protobuf:"varint,2,opt,name=httpStatus,proto3" json:"httpStatus,omitempty"`
	Location        string                 `protobuf:"bytes,3,opt,name=location,proto3" json:"location,omitempty"`
	RemoteAddr      string                 `protobuf:"bytes,4,opt,name=remoteAddr,proto3" json:"remoteAddr,omitempty"`
	ResponseHeaders []*HttpHeaderPair      `protobuf:"bytes,5,rep,name=responseHeaders,proto3" json:"responseHeaders,omitempty"`
	unknownFields   protoimpl.UnknownFields
	sizeCache       protoimpl.SizeCache
}

func (x *GetURLRedirect) Reset() {
	*x = GetURLRedirect{}
	mi := &file_daemon_started_service_proto_msgTypes[117]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *GetURLRedirect) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*GetURLRedirect) ProtoMessage() {}

func (x *GetURLRedirect) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[117]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use GetURLRedirect.ProtoReflect.Descriptor instead.
func (*GetURLRedirect) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{117}
}

func (x *GetURLRedirect) GetLink() string {
	if x != nil {
		return x.Link
	}
	return ""
}

func (x *GetURLRedirect) GetHttpStatus() uint32 {
	if x != nil {
		return x.HttpStatus
	}
	return 0
}

func (x *GetURLRedirect) GetLocation() string {
	if x != nil {
		return x.Location
	}
	return ""
}

func (x *GetURLRedirect) GetRemoteAddr() string {
	if x != nil {
		return x.RemoteAddr
	}
	return ""
}

func (x *GetURLRedirect) GetResponseHeaders() []*HttpHeaderPair {
	if x != nil {
		return x.ResponseHeaders
	}
	return nil
}

// On whose behalf the test runs. All fields are optional; fill those the
// rules use to tell sources apart on the given platform.
type ConnectionTestSource struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Inbound       string                 `protobuf:"bytes,1,opt,name=inbound,proto3" json:"inbound,omitempty"`         // inbound tag; empty — no inbound
	PackageName   string                 `protobuf:"bytes,2,opt,name=packageName,proto3" json:"packageName,omitempty"` // Android
	Uid           int32                  `protobuf:"varint,3,opt,name=uid,proto3" json:"uid,omitempty"`                // 0 — not set; on Android derived from packageName when the platform provides a package manager (§7)
	ProcessPath   string                 `protobuf:"bytes,4,opt,name=processPath,proto3" json:"processPath,omitempty"` // desktop
	SourceIP      string                 `protobuf:"bytes,5,opt,name=sourceIP,proto3" json:"sourceIP,omitempty"`       // router: address of a LAN device
	SourceMAC     string                 `protobuf:"bytes,6,opt,name=sourceMAC,proto3" json:"sourceMAC,omitempty"`
	AuthUser      string                 `protobuf:"bytes,7,opt,name=authUser,proto3" json:"authUser,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *ConnectionTestSource) Reset() {
	*x = ConnectionTestSource{}
	mi := &file_daemon_started_service_proto_msgTypes[118]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ConnectionTestSource) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ConnectionTestSource) ProtoMessage() {}

func (x *ConnectionTestSource) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[118]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use ConnectionTestSource.ProtoReflect.Descriptor instead.
func (*ConnectionTestSource) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{118}
}

func (x *ConnectionTestSource) GetInbound() string {
	if x != nil {
		return x.Inbound
	}
	return ""
}

func (x *ConnectionTestSource) GetPackageName() string {
	if x != nil {
		return x.PackageName
	}
	return ""
}

func (x *ConnectionTestSource) GetUid() int32 {
	if x != nil {
		return x.Uid
	}
	return 0
}

func (x *ConnectionTestSource) GetProcessPath() string {
	if x != nil {
		return x.ProcessPath
	}
	return ""
}

func (x *ConnectionTestSource) GetSourceIP() string {
	if x != nil {
		return x.SourceIP
	}
	return ""
}

func (x *ConnectionTestSource) GetSourceMAC() string {
	if x != nil {
		return x.SourceMAC
	}
	return ""
}

func (x *ConnectionTestSource) GetAuthUser() string {
	if x != nil {
		return x.AuthUser
	}
	return ""
}

type ConnectionTestRequest struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Link          string                 `protobuf:"bytes,1,opt,name=link,proto3" json:"link,omitempty"`               // http/https URL
	OutboundTag   string                 `protobuf:"bytes,2,opt,name=outboundTag,proto3" json:"outboundTag,omitempty"` // empty — through the router; a tag — directly through that node or endpoint
	Source        *ConnectionTestSource  `protobuf:"bytes,3,opt,name=source,proto3" json:"source,omitempty"`
	AppDNS        bool                   `protobuf:"varint,4,opt,name=appDNS,proto3" json:"appDNS,omitempty"`      // first issue the DNS queries the app would issue
	ConnectIP     string                 `protobuf:"bytes,5,opt,name=connectIP,proto3" json:"connectIP,omitempty"` // connect to this address instead of the DNS answer
	Fresh         bool                   `protobuf:"varint,6,opt,name=fresh,proto3" json:"fresh,omitempty"`        // false — as in operation (cache, live connections); true — everything from scratch
	Depth         ConnectionTestDepth    `protobuf:"varint,7,opt,name=depth,proto3,enum=daemon.ConnectionTestDepth" json:"depth,omitempty"`
	Network       string                 `protobuf:"bytes,8,opt,name=network,proto3" json:"network,omitempty"`     // "tcp" (default) or "udp"
	Timeout       uint32                 `protobuf:"varint,9,opt,name=timeout,proto3" json:"timeout,omitempty"`    // ms; 0 — default 15000; ceiling 60000
	MaxBytes      uint32                 `protobuf:"varint,10,opt,name=maxBytes,proto3" json:"maxBytes,omitempty"` // as in GetURLViaOutbound: default 256 KiB, ceiling 1 MiB
	Headers       []*HttpHeaderPair      `protobuf:"bytes,11,rep,name=headers,proto3" json:"headers,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *ConnectionTestRequest) Reset() {
	*x = ConnectionTestRequest{}
	mi := &file_daemon_started_service_proto_msgTypes[119]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ConnectionTestRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ConnectionTestRequest) ProtoMessage() {}

func (x *ConnectionTestRequest) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[119]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use ConnectionTestRequest.ProtoReflect.Descriptor instead.
func (*ConnectionTestRequest) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{119}
}

func (x *ConnectionTestRequest) GetLink() string {
	if x != nil {
		return x.Link
	}
	return ""
}

func (x *ConnectionTestRequest) GetOutboundTag() string {
	if x != nil {
		return x.OutboundTag
	}
	return ""
}

func (x *ConnectionTestRequest) GetSource() *ConnectionTestSource {
	if x != nil {
		return x.Source
	}
	return nil
}

func (x *ConnectionTestRequest) GetAppDNS() bool {
	if x != nil {
		return x.AppDNS
	}
	return false
}

func (x *ConnectionTestRequest) GetConnectIP() string {
	if x != nil {
		return x.ConnectIP
	}
	return ""
}

func (x *ConnectionTestRequest) GetFresh() bool {
	if x != nil {
		return x.Fresh
	}
	return false
}

func (x *ConnectionTestRequest) GetDepth() ConnectionTestDepth {
	if x != nil {
		return x.Depth
	}
	return ConnectionTestDepth_DEPTH_HTTP
}

func (x *ConnectionTestRequest) GetNetwork() string {
	if x != nil {
		return x.Network
	}
	return ""
}

func (x *ConnectionTestRequest) GetTimeout() uint32 {
	if x != nil {
		return x.Timeout
	}
	return 0
}

func (x *ConnectionTestRequest) GetMaxBytes() uint32 {
	if x != nil {
		return x.MaxBytes
	}
	return 0
}

func (x *ConnectionTestRequest) GetHeaders() []*HttpHeaderPair {
	if x != nil {
		return x.Headers
	}
	return nil
}

type ConnectionTestAttr struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Key           string                 `protobuf:"bytes,1,opt,name=key,proto3" json:"key,omitempty"`
	Value         string                 `protobuf:"bytes,2,opt,name=value,proto3" json:"value,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *ConnectionTestAttr) Reset() {
	*x = ConnectionTestAttr{}
	mi := &file_daemon_started_service_proto_msgTypes[120]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ConnectionTestAttr) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ConnectionTestAttr) ProtoMessage() {}

func (x *ConnectionTestAttr) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[120]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use ConnectionTestAttr.ProtoReflect.Descriptor instead.
func (*ConnectionTestAttr) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{120}
}

func (x *ConnectionTestAttr) GetKey() string {
	if x != nil {
		return x.Key
	}
	return ""
}

func (x *ConnectionTestAttr) GetValue() string {
	if x != nil {
		return x.Value
	}
	return ""
}

type ConnectionTestStage struct {
	state         protoimpl.MessageState    `protogen:"open.v1"`
	Id            uint32                    `protobuf:"varint,1,opt,name=id,proto3" json:"id,omitempty"`           // unique within the test, increasing
	Parent        uint32                    `protobuf:"varint,2,opt,name=parent,proto3" json:"parent,omitempty"`   // 0 — top-level stage
	Kind          string                    `protobuf:"bytes,3,opt,name=kind,proto3" json:"kind,omitempty"`        // vocabulary — §4
	Subject       string                    `protobuf:"bytes,4,opt,name=subject,proto3" json:"subject,omitempty"`  // what the stage is about: tag, domain, address
	StartMs       uint32                    `protobuf:"varint,5,opt,name=startMs,proto3" json:"startMs,omitempty"` // since the start of the test
	DurationMs    uint32                    `protobuf:"varint,6,opt,name=durationMs,proto3" json:"durationMs,omitempty"`
	Result        ConnectionTestStageResult `protobuf:"varint,7,opt,name=result,proto3,enum=daemon.ConnectionTestStageResult" json:"result,omitempty"`
	Error         string                    `protobuf:"bytes,8,opt,name=error,proto3" json:"error,omitempty"` // the cause as is; empty unless FAILED
	Attrs         []*ConnectionTestAttr     `protobuf:"bytes,9,rep,name=attrs,proto3" json:"attrs,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *ConnectionTestStage) Reset() {
	*x = ConnectionTestStage{}
	mi := &file_daemon_started_service_proto_msgTypes[121]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ConnectionTestStage) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ConnectionTestStage) ProtoMessage() {}

func (x *ConnectionTestStage) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[121]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use ConnectionTestStage.ProtoReflect.Descriptor instead.
func (*ConnectionTestStage) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{121}
}

func (x *ConnectionTestStage) GetId() uint32 {
	if x != nil {
		return x.Id
	}
	return 0
}

func (x *ConnectionTestStage) GetParent() uint32 {
	if x != nil {
		return x.Parent
	}
	return 0
}

func (x *ConnectionTestStage) GetKind() string {
	if x != nil {
		return x.Kind
	}
	return ""
}

func (x *ConnectionTestStage) GetSubject() string {
	if x != nil {
		return x.Subject
	}
	return ""
}

func (x *ConnectionTestStage) GetStartMs() uint32 {
	if x != nil {
		return x.StartMs
	}
	return 0
}

func (x *ConnectionTestStage) GetDurationMs() uint32 {
	if x != nil {
		return x.DurationMs
	}
	return 0
}

func (x *ConnectionTestStage) GetResult() ConnectionTestStageResult {
	if x != nil {
		return x.Result
	}
	return ConnectionTestStageResult_STAGE_RUNNING
}

func (x *ConnectionTestStage) GetError() string {
	if x != nil {
		return x.Error
	}
	return ""
}

func (x *ConnectionTestStage) GetAttrs() []*ConnectionTestAttr {
	if x != nil {
		return x.Attrs
	}
	return nil
}

type ConnectionTestFinding struct {
	state         protoimpl.MessageState     `protogen:"open.v1"`
	Code          string                     `protobuf:"bytes,1,opt,name=code,proto3" json:"code,omitempty"` // vocabulary — §6
	Level         ConnectionTestFindingLevel `protobuf:"varint,2,opt,name=level,proto3,enum=daemon.ConnectionTestFindingLevel" json:"level,omitempty"`
	Stages        []uint32                   `protobuf:"varint,3,rep,packed,name=stages,proto3" json:"stages,omitempty"` // stages it refers to
	Attrs         []*ConnectionTestAttr      `protobuf:"bytes,4,rep,name=attrs,proto3" json:"attrs,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *ConnectionTestFinding) Reset() {
	*x = ConnectionTestFinding{}
	mi := &file_daemon_started_service_proto_msgTypes[122]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ConnectionTestFinding) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ConnectionTestFinding) ProtoMessage() {}

func (x *ConnectionTestFinding) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[122]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use ConnectionTestFinding.ProtoReflect.Descriptor instead.
func (*ConnectionTestFinding) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{122}
}

func (x *ConnectionTestFinding) GetCode() string {
	if x != nil {
		return x.Code
	}
	return ""
}

func (x *ConnectionTestFinding) GetLevel() ConnectionTestFindingLevel {
	if x != nil {
		return x.Level
	}
	return ConnectionTestFindingLevel_FINDING_INFO
}

func (x *ConnectionTestFinding) GetStages() []uint32 {
	if x != nil {
		return x.Stages
	}
	return nil
}

func (x *ConnectionTestFinding) GetAttrs() []*ConnectionTestAttr {
	if x != nil {
		return x.Attrs
	}
	return nil
}

type ConnectionTestResult struct {
	state            protoimpl.MessageState   `protogen:"open.v1"`
	Error            string                   `protobuf:"bytes,1,opt,name=error,proto3" json:"error,omitempty"`          // error of the test itself (invalid request); empty — the test ran
	RootCause        uint32                   `protobuf:"varint,2,opt,name=rootCause,proto3" json:"rootCause,omitempty"` // stage id; 0 — the path was completed
	Findings         []*ConnectionTestFinding `protobuf:"bytes,3,rep,name=findings,proto3" json:"findings,omitempty"`
	HttpStatus       uint32                   `protobuf:"varint,4,opt,name=httpStatus,proto3" json:"httpStatus,omitempty"`
	Body             []byte                   `protobuf:"bytes,5,opt,name=body,proto3" json:"body,omitempty"`
	Truncated        bool                     `protobuf:"varint,6,opt,name=truncated,proto3" json:"truncated,omitempty"`
	ContentType      string                   `protobuf:"bytes,7,opt,name=contentType,proto3" json:"contentType,omitempty"`
	ElapsedMs        uint32                   `protobuf:"varint,8,opt,name=elapsedMs,proto3" json:"elapsedMs,omitempty"`
	StagesTruncated  bool                     `protobuf:"varint,9,opt,name=stagesTruncated,proto3" json:"stagesTruncated,omitempty"` // the stage cap (§5.15) was hit; the tree is incomplete
	ResponseHeaders  []*HttpHeaderPair        `protobuf:"bytes,10,rep,name=responseHeaders,proto3" json:"responseHeaders,omitempty"` // SPEC 058 §2.4 rules
	HeadersTruncated bool                     `protobuf:"varint,11,opt,name=headersTruncated,proto3" json:"headersTruncated,omitempty"`
	unknownFields    protoimpl.UnknownFields
	sizeCache        protoimpl.SizeCache
}

func (x *ConnectionTestResult) Reset() {
	*x = ConnectionTestResult{}
	mi := &file_daemon_started_service_proto_msgTypes[123]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ConnectionTestResult) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ConnectionTestResult) ProtoMessage() {}

func (x *ConnectionTestResult) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[123]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use ConnectionTestResult.ProtoReflect.Descriptor instead.
func (*ConnectionTestResult) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{123}
}

func (x *ConnectionTestResult) GetError() string {
	if x != nil {
		return x.Error
	}
	return ""
}

func (x *ConnectionTestResult) GetRootCause() uint32 {
	if x != nil {
		return x.RootCause
	}
	return 0
}

func (x *ConnectionTestResult) GetFindings() []*ConnectionTestFinding {
	if x != nil {
		return x.Findings
	}
	return nil
}

func (x *ConnectionTestResult) GetHttpStatus() uint32 {
	if x != nil {
		return x.HttpStatus
	}
	return 0
}

func (x *ConnectionTestResult) GetBody() []byte {
	if x != nil {
		return x.Body
	}
	return nil
}

func (x *ConnectionTestResult) GetTruncated() bool {
	if x != nil {
		return x.Truncated
	}
	return false
}

func (x *ConnectionTestResult) GetContentType() string {
	if x != nil {
		return x.ContentType
	}
	return ""
}

func (x *ConnectionTestResult) GetElapsedMs() uint32 {
	if x != nil {
		return x.ElapsedMs
	}
	return 0
}

func (x *ConnectionTestResult) GetStagesTruncated() bool {
	if x != nil {
		return x.StagesTruncated
	}
	return false
}

func (x *ConnectionTestResult) GetResponseHeaders() []*HttpHeaderPair {
	if x != nil {
		return x.ResponseHeaders
	}
	return nil
}

func (x *ConnectionTestResult) GetHeadersTruncated() bool {
	if x != nil {
		return x.HeadersTruncated
	}
	return false
}

type ConnectionTestProgress struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// Types that are valid to be assigned to Event:
	//
	//	*ConnectionTestProgress_Stage
	//	*ConnectionTestProgress_Result
	Event         isConnectionTestProgress_Event `protobuf_oneof:"event"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *ConnectionTestProgress) Reset() {
	*x = ConnectionTestProgress{}
	mi := &file_daemon_started_service_proto_msgTypes[124]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ConnectionTestProgress) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ConnectionTestProgress) ProtoMessage() {}

func (x *ConnectionTestProgress) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[124]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use ConnectionTestProgress.ProtoReflect.Descriptor instead.
func (*ConnectionTestProgress) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{124}
}

func (x *ConnectionTestProgress) GetEvent() isConnectionTestProgress_Event {
	if x != nil {
		return x.Event
	}
	return nil
}

func (x *ConnectionTestProgress) GetStage() *ConnectionTestStage {
	if x != nil {
		if x, ok := x.Event.(*ConnectionTestProgress_Stage); ok {
			return x.Stage
		}
	}
	return nil
}

func (x *ConnectionTestProgress) GetResult() *ConnectionTestResult {
	if x != nil {
		if x, ok := x.Event.(*ConnectionTestProgress_Result); ok {
			return x.Result
		}
	}
	return nil
}

type isConnectionTestProgress_Event interface {
	isConnectionTestProgress_Event()
}

type ConnectionTestProgress_Stage struct {
	Stage *ConnectionTestStage `protobuf:"bytes,1,opt,name=stage,proto3,oneof"` // a new stage (RUNNING) or its completion — same id
}

type ConnectionTestProgress_Result struct {
	Result *ConnectionTestResult `protobuf:"bytes,2,opt,name=result,proto3,oneof"` // the last message of the stream
}

func (*ConnectionTestProgress_Stage) isConnectionTestProgress_Event() {}

func (*ConnectionTestProgress_Result) isConnectionTestProgress_Event() {}

type Rule struct {
	state   protoimpl.MessageState `protogen:"open.v1"`
	Type    string                 `protobuf:"bytes,1,opt,name=type,proto3" json:"type,omitempty"`
	Payload string                 `protobuf:"bytes,2,opt,name=payload,proto3" json:"payload,omitempty"`
	Action  string                 `protobuf:"bytes,3,opt,name=action,proto3" json:"action,omitempty"`
	IsDNS   bool                   `protobuf:"varint,4,opt,name=isDNS,proto3" json:"isDNS,omitempty"`
	// SPEC 167 — position in route.rules (isDNS false) or dns.rules (isDNS true) of
	// the running config, and the matches of that rule since the core started. The
	// last entry of each list is its final (type "final", index = number of rules).
	Index      int32  `protobuf:"varint,5,opt,name=index,proto3" json:"index,omitempty"`
	MatchCount uint64 `protobuf:"varint,6,opt,name=matchCount,proto3" json:"matchCount,omitempty"`
	// SPEC 167 — bytes of the connections the rule chose the route for, closed and
	// open, from the client (upload) and to it (download); zero for DNS entries.
	Upload        int64 `protobuf:"varint,7,opt,name=upload,proto3" json:"upload,omitempty"`
	Download      int64 `protobuf:"varint,8,opt,name=download,proto3" json:"download,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *Rule) Reset() {
	*x = Rule{}
	mi := &file_daemon_started_service_proto_msgTypes[125]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *Rule) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*Rule) ProtoMessage() {}

func (x *Rule) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[125]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use Rule.ProtoReflect.Descriptor instead.
func (*Rule) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{125}
}

func (x *Rule) GetType() string {
	if x != nil {
		return x.Type
	}
	return ""
}

func (x *Rule) GetPayload() string {
	if x != nil {
		return x.Payload
	}
	return ""
}

func (x *Rule) GetAction() string {
	if x != nil {
		return x.Action
	}
	return ""
}

func (x *Rule) GetIsDNS() bool {
	if x != nil {
		return x.IsDNS
	}
	return false
}

func (x *Rule) GetIndex() int32 {
	if x != nil {
		return x.Index
	}
	return 0
}

func (x *Rule) GetMatchCount() uint64 {
	if x != nil {
		return x.MatchCount
	}
	return 0
}

func (x *Rule) GetUpload() int64 {
	if x != nil {
		return x.Upload
	}
	return 0
}

func (x *Rule) GetDownload() int64 {
	if x != nil {
		return x.Download
	}
	return 0
}

type RuleList struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Rules         []*Rule                `protobuf:"bytes,1,rep,name=rules,proto3" json:"rules,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *RuleList) Reset() {
	*x = RuleList{}
	mi := &file_daemon_started_service_proto_msgTypes[126]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *RuleList) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*RuleList) ProtoMessage() {}

func (x *RuleList) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[126]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use RuleList.ProtoReflect.Descriptor instead.
func (*RuleList) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{126}
}

func (x *RuleList) GetRules() []*Rule {
	if x != nil {
		return x.Rules
	}
	return nil
}

// SPEC 018 — one structured DNS resolution. source is the resolver verb
// (exchanged/cached/optimistic/refreshed/failed); processInfo carries app attribution
// (package/uid) the text log lacks. Reuses the existing ProcessInfo message.
// failed+error cover timeout/SERVFAIL/rejected (пункт 1); rcode is -1 when there was no
// response. answers is the full response.Answer (CNAME hops + A/AAAA) in wire order, only
// populated when the subscriber set includeAnswers (пункт 2).
type SubscribeDNSQueriesRequest struct {
	state          protoimpl.MessageState `protogen:"open.v1"`
	IncludeAnswers bool                   `protobuf:"varint,1,opt,name=includeAnswers,proto3" json:"includeAnswers,omitempty"`
	unknownFields  protoimpl.UnknownFields
	sizeCache      protoimpl.SizeCache
}

func (x *SubscribeDNSQueriesRequest) Reset() {
	*x = SubscribeDNSQueriesRequest{}
	mi := &file_daemon_started_service_proto_msgTypes[127]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *SubscribeDNSQueriesRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*SubscribeDNSQueriesRequest) ProtoMessage() {}

func (x *SubscribeDNSQueriesRequest) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[127]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use SubscribeDNSQueriesRequest.ProtoReflect.Descriptor instead.
func (*SubscribeDNSQueriesRequest) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{127}
}

func (x *SubscribeDNSQueriesRequest) GetIncludeAnswers() bool {
	if x != nil {
		return x.IncludeAnswers
	}
	return false
}

type DnsQueryEvent struct {
	state       protoimpl.MessageState `protogen:"open.v1"`
	Domain      string                 `protobuf:"bytes,1,opt,name=domain,proto3" json:"domain,omitempty"`
	QueryType   uint32                 `protobuf:"varint,2,opt,name=queryType,proto3" json:"queryType,omitempty"`
	Rcode       int32                  `protobuf:"varint,3,opt,name=rcode,proto3" json:"rcode,omitempty"`
	Ttl         uint32                 `protobuf:"varint,4,opt,name=ttl,proto3" json:"ttl,omitempty"`
	Source      string                 `protobuf:"bytes,5,opt,name=source,proto3" json:"source,omitempty"`
	ProcessInfo *ProcessInfo           `protobuf:"bytes,6,opt,name=processInfo,proto3" json:"processInfo,omitempty"`
	Failed      bool                   `protobuf:"varint,7,opt,name=failed,proto3" json:"failed,omitempty"`
	Error       string                 `protobuf:"bytes,8,opt,name=error,proto3" json:"error,omitempty"`
	Answers     []*DnsAnswer           `protobuf:"bytes,9,rep,name=answers,proto3" json:"answers,omitempty"`
	// SPEC 018 — which DNS server (transport) resolved this, and the outbound channel that
	// server is bound to. A selector tag is resolved to the live node via Now() server-side.
	// outbound is empty on cached/optimistic paths (the query never left the device).
	DnsServer     string   `protobuf:"bytes,10,opt,name=dnsServer,proto3" json:"dnsServer,omitempty"`
	DnsServerType string   `protobuf:"bytes,11,opt,name=dnsServerType,proto3" json:"dnsServerType,omitempty"`
	Outbound      []string `protobuf:"bytes,12,rep,name=outbound,proto3" json:"outbound,omitempty"`
	// SPEC 035 — group probe trace. dnsGroupPath is the group nesting INSIDE-OUT
	// (empty = the query did not go through a group); attempts is the probe
	// chronology snapshotted at answer time (fan stragglers that resolved later
	// are absent by design — the full picture is GetDNSGroups); fanned marks a
	// query that involved a fan-out (rescue / election / parallel); survival
	// marks an answer obtained via the least dirty server when no member was
	// clean (degradation would otherwise be invisible in the stream).
	DnsGroupPath  []string           `protobuf:"bytes,13,rep,name=dnsGroupPath,proto3" json:"dnsGroupPath,omitempty"`
	Attempts      []*DnsGroupAttempt `protobuf:"bytes,14,rep,name=attempts,proto3" json:"attempts,omitempty"`
	Fanned        bool               `protobuf:"varint,15,opt,name=fanned,proto3" json:"fanned,omitempty"`
	Survival      bool               `protobuf:"varint,16,opt,name=survival,proto3" json:"survival,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *DnsQueryEvent) Reset() {
	*x = DnsQueryEvent{}
	mi := &file_daemon_started_service_proto_msgTypes[128]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *DnsQueryEvent) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*DnsQueryEvent) ProtoMessage() {}

func (x *DnsQueryEvent) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[128]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use DnsQueryEvent.ProtoReflect.Descriptor instead.
func (*DnsQueryEvent) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{128}
}

func (x *DnsQueryEvent) GetDomain() string {
	if x != nil {
		return x.Domain
	}
	return ""
}

func (x *DnsQueryEvent) GetQueryType() uint32 {
	if x != nil {
		return x.QueryType
	}
	return 0
}

func (x *DnsQueryEvent) GetRcode() int32 {
	if x != nil {
		return x.Rcode
	}
	return 0
}

func (x *DnsQueryEvent) GetTtl() uint32 {
	if x != nil {
		return x.Ttl
	}
	return 0
}

func (x *DnsQueryEvent) GetSource() string {
	if x != nil {
		return x.Source
	}
	return ""
}

func (x *DnsQueryEvent) GetProcessInfo() *ProcessInfo {
	if x != nil {
		return x.ProcessInfo
	}
	return nil
}

func (x *DnsQueryEvent) GetFailed() bool {
	if x != nil {
		return x.Failed
	}
	return false
}

func (x *DnsQueryEvent) GetError() string {
	if x != nil {
		return x.Error
	}
	return ""
}

func (x *DnsQueryEvent) GetAnswers() []*DnsAnswer {
	if x != nil {
		return x.Answers
	}
	return nil
}

func (x *DnsQueryEvent) GetDnsServer() string {
	if x != nil {
		return x.DnsServer
	}
	return ""
}

func (x *DnsQueryEvent) GetDnsServerType() string {
	if x != nil {
		return x.DnsServerType
	}
	return ""
}

func (x *DnsQueryEvent) GetOutbound() []string {
	if x != nil {
		return x.Outbound
	}
	return nil
}

func (x *DnsQueryEvent) GetDnsGroupPath() []string {
	if x != nil {
		return x.DnsGroupPath
	}
	return nil
}

func (x *DnsQueryEvent) GetAttempts() []*DnsGroupAttempt {
	if x != nil {
		return x.Attempts
	}
	return nil
}

func (x *DnsQueryEvent) GetFanned() bool {
	if x != nil {
		return x.Fanned
	}
	return false
}

func (x *DnsQueryEvent) GetSurvival() bool {
	if x != nil {
		return x.Survival
	}
	return false
}

// One resolved member probe of a DNS group (SPEC 035). outcome vocabulary:
// answered | timeout | network_error | servfail ("answered" includes NXDOMAIN
// and empty answers — they are valid responses, not failures).
type DnsGroupAttempt struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Server        string                 `protobuf:"bytes,1,opt,name=server,proto3" json:"server,omitempty"`
	ServerType    string                 `protobuf:"bytes,2,opt,name=serverType,proto3" json:"serverType,omitempty"`
	Outcome       string                 `protobuf:"bytes,3,opt,name=outcome,proto3" json:"outcome,omitempty"`
	RttMs         uint32                 `protobuf:"varint,4,opt,name=rttMs,proto3" json:"rttMs,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *DnsGroupAttempt) Reset() {
	*x = DnsGroupAttempt{}
	mi := &file_daemon_started_service_proto_msgTypes[129]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *DnsGroupAttempt) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*DnsGroupAttempt) ProtoMessage() {}

func (x *DnsGroupAttempt) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[129]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use DnsGroupAttempt.ProtoReflect.Descriptor instead.
func (*DnsGroupAttempt) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{129}
}

func (x *DnsGroupAttempt) GetServer() string {
	if x != nil {
		return x.Server
	}
	return ""
}

func (x *DnsGroupAttempt) GetServerType() string {
	if x != nil {
		return x.ServerType
	}
	return ""
}

func (x *DnsGroupAttempt) GetOutcome() string {
	if x != nil {
		return x.Outcome
	}
	return ""
}

func (x *DnsGroupAttempt) GetRttMs() uint32 {
	if x != nil {
		return x.RttMs
	}
	return 0
}

type DnsAnswer struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Name          string                 `protobuf:"bytes,1,opt,name=name,proto3" json:"name,omitempty"`
	Type          uint32                 `protobuf:"varint,2,opt,name=type,proto3" json:"type,omitempty"`
	Rdata         string                 `protobuf:"bytes,3,opt,name=rdata,proto3" json:"rdata,omitempty"`
	Ttl           uint32                 `protobuf:"varint,4,opt,name=ttl,proto3" json:"ttl,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *DnsAnswer) Reset() {
	*x = DnsAnswer{}
	mi := &file_daemon_started_service_proto_msgTypes[130]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *DnsAnswer) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*DnsAnswer) ProtoMessage() {}

func (x *DnsAnswer) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[130]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use DnsAnswer.ProtoReflect.Descriptor instead.
func (*DnsAnswer) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{130}
}

func (x *DnsAnswer) GetName() string {
	if x != nil {
		return x.Name
	}
	return ""
}

func (x *DnsAnswer) GetType() uint32 {
	if x != nil {
		return x.Type
	}
	return 0
}

func (x *DnsAnswer) GetRdata() string {
	if x != nil {
		return x.Rdata
	}
	return ""
}

func (x *DnsAnswer) GetTtl() uint32 {
	if x != nil {
		return x.Ttl
	}
	return 0
}

// SPEC 019 v2 — the round_robin rotation pool of a urltest group. One PoolSlot per fixed
// slot. delay is the node's last test result in ms; 0 means dead/not-measured (a live node
// is clamped to >= 1 server-side). A non-round_robin group (selector/least_test) returns an
// empty slots list — "this group has no pool", not an error.
type GetPoolRequest struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	GroupTag      string                 `protobuf:"bytes,1,opt,name=groupTag,proto3" json:"groupTag,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *GetPoolRequest) Reset() {
	*x = GetPoolRequest{}
	mi := &file_daemon_started_service_proto_msgTypes[131]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *GetPoolRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*GetPoolRequest) ProtoMessage() {}

func (x *GetPoolRequest) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[131]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use GetPoolRequest.ProtoReflect.Descriptor instead.
func (*GetPoolRequest) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{131}
}

func (x *GetPoolRequest) GetGroupTag() string {
	if x != nil {
		return x.GroupTag
	}
	return ""
}

// GetGroup: the tag of the group (SPEC 168 §6.1). lx_command block.
type GetGroupRequest struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Tag           string                 `protobuf:"bytes,1,opt,name=tag,proto3" json:"tag,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *GetGroupRequest) Reset() {
	*x = GetGroupRequest{}
	mi := &file_daemon_started_service_proto_msgTypes[132]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *GetGroupRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*GetGroupRequest) ProtoMessage() {}

func (x *GetGroupRequest) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[132]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use GetGroupRequest.ProtoReflect.Descriptor instead.
func (*GetGroupRequest) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{132}
}

func (x *GetGroupRequest) GetTag() string {
	if x != nil {
		return x.Tag
	}
	return ""
}

type PoolSlot struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	Slot  uint32                 `protobuf:"varint,1,opt,name=slot,proto3" json:"slot,omitempty"`
	Tag   string                 `protobuf:"bytes,2,opt,name=tag,proto3" json:"tag,omitempty"`
	Delay uint32                 `protobuf:"varint,3,opt,name=delay,proto3" json:"delay,omitempty"`
	// SPEC 138 — the self-heal state of the node in the slot. quarantined: taken out of
	// rotation for failing more than its neighbours, until the next scheduled run, manual
	// run or network change. connections / confirmedFailures: the slot counters since the
	// node took the slot, both halved when connections reaches 256. All zero outside
	// round_robin.
	Quarantined       bool   `protobuf:"varint,4,opt,name=quarantined,proto3" json:"quarantined,omitempty"`
	Connections       uint32 `protobuf:"varint,5,opt,name=connections,proto3" json:"connections,omitempty"`
	ConfirmedFailures uint32 `protobuf:"varint,6,opt,name=confirmedFailures,proto3" json:"confirmedFailures,omitempty"`
	unknownFields     protoimpl.UnknownFields
	sizeCache         protoimpl.SizeCache
}

func (x *PoolSlot) Reset() {
	*x = PoolSlot{}
	mi := &file_daemon_started_service_proto_msgTypes[133]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *PoolSlot) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*PoolSlot) ProtoMessage() {}

func (x *PoolSlot) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[133]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use PoolSlot.ProtoReflect.Descriptor instead.
func (*PoolSlot) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{133}
}

func (x *PoolSlot) GetSlot() uint32 {
	if x != nil {
		return x.Slot
	}
	return 0
}

func (x *PoolSlot) GetTag() string {
	if x != nil {
		return x.Tag
	}
	return ""
}

func (x *PoolSlot) GetDelay() uint32 {
	if x != nil {
		return x.Delay
	}
	return 0
}

func (x *PoolSlot) GetQuarantined() bool {
	if x != nil {
		return x.Quarantined
	}
	return false
}

func (x *PoolSlot) GetConnections() uint32 {
	if x != nil {
		return x.Connections
	}
	return 0
}

func (x *PoolSlot) GetConfirmedFailures() uint32 {
	if x != nil {
		return x.ConfirmedFailures
	}
	return 0
}

type PoolList struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	Slots []*PoolSlot            `protobuf:"bytes,1,rep,name=slots,proto3" json:"slots,omitempty"`
	// SPEC 138 — the group-wide self-heal state. shiftedKeys: keys moved off their own slot;
	// markedKeys: keys marked as an address problem (reset by the scheduled run, a manual
	// run or a network change). frozen: the self-heal infers nothing for now after a
	// platform signal (wake, network change, a clock jump); frozenSeconds is what is left
	// of it, rounded up.
	ShiftedKeys   uint32 `protobuf:"varint,2,opt,name=shiftedKeys,proto3" json:"shiftedKeys,omitempty"`
	MarkedKeys    uint32 `protobuf:"varint,3,opt,name=markedKeys,proto3" json:"markedKeys,omitempty"`
	Frozen        bool   `protobuf:"varint,4,opt,name=frozen,proto3" json:"frozen,omitempty"`
	FrozenSeconds uint32 `protobuf:"varint,5,opt,name=frozenSeconds,proto3" json:"frozenSeconds,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *PoolList) Reset() {
	*x = PoolList{}
	mi := &file_daemon_started_service_proto_msgTypes[134]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *PoolList) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*PoolList) ProtoMessage() {}

func (x *PoolList) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[134]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use PoolList.ProtoReflect.Descriptor instead.
func (*PoolList) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{134}
}

func (x *PoolList) GetSlots() []*PoolSlot {
	if x != nil {
		return x.Slots
	}
	return nil
}

func (x *PoolList) GetShiftedKeys() uint32 {
	if x != nil {
		return x.ShiftedKeys
	}
	return 0
}

func (x *PoolList) GetMarkedKeys() uint32 {
	if x != nil {
		return x.MarkedKeys
	}
	return 0
}

func (x *PoolList) GetFrozen() bool {
	if x != nil {
		return x.Frozen
	}
	return false
}

func (x *PoolList) GetFrozenSeconds() uint32 {
	if x != nil {
		return x.FrozenSeconds
	}
	return 0
}

// SPEC 035 v3 — point-in-time record snapshot of every DNS group in the
// config (groups are few; the UI draws them all, so there is no per-tag
// request). clean = zero live errors; lastErrorAgeMs: age of the newest live
// error, -1 = none; liveWins: live win records (fastest mode);
// current = the group's sticky target; lastRttMs: last successful probe,
// 0 = never measured. The UI derives "when does it clear" from the ages and
// the error_ttl/win_ttl it knows from the config.
type DnsGroupMember struct {
	state          protoimpl.MessageState `protogen:"open.v1"`
	Tag            string                 `protobuf:"bytes,1,opt,name=tag,proto3" json:"tag,omitempty"`
	ServerType     string                 `protobuf:"bytes,2,opt,name=serverType,proto3" json:"serverType,omitempty"`
	Clean          bool                   `protobuf:"varint,3,opt,name=clean,proto3" json:"clean,omitempty"`
	LiveErrors     uint32                 `protobuf:"varint,4,opt,name=liveErrors,proto3" json:"liveErrors,omitempty"`
	LastErrorAgeMs int64                  `protobuf:"varint,5,opt,name=lastErrorAgeMs,proto3" json:"lastErrorAgeMs,omitempty"`
	LiveWins       uint32                 `protobuf:"varint,6,opt,name=liveWins,proto3" json:"liveWins,omitempty"`
	Current        bool                   `protobuf:"varint,7,opt,name=current,proto3" json:"current,omitempty"`
	LastRttMs      uint32                 `protobuf:"varint,8,opt,name=lastRttMs,proto3" json:"lastRttMs,omitempty"`
	unknownFields  protoimpl.UnknownFields
	sizeCache      protoimpl.SizeCache
}

func (x *DnsGroupMember) Reset() {
	*x = DnsGroupMember{}
	mi := &file_daemon_started_service_proto_msgTypes[135]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *DnsGroupMember) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*DnsGroupMember) ProtoMessage() {}

func (x *DnsGroupMember) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[135]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use DnsGroupMember.ProtoReflect.Descriptor instead.
func (*DnsGroupMember) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{135}
}

func (x *DnsGroupMember) GetTag() string {
	if x != nil {
		return x.Tag
	}
	return ""
}

func (x *DnsGroupMember) GetServerType() string {
	if x != nil {
		return x.ServerType
	}
	return ""
}

func (x *DnsGroupMember) GetClean() bool {
	if x != nil {
		return x.Clean
	}
	return false
}

func (x *DnsGroupMember) GetLiveErrors() uint32 {
	if x != nil {
		return x.LiveErrors
	}
	return 0
}

func (x *DnsGroupMember) GetLastErrorAgeMs() int64 {
	if x != nil {
		return x.LastErrorAgeMs
	}
	return 0
}

func (x *DnsGroupMember) GetLiveWins() uint32 {
	if x != nil {
		return x.LiveWins
	}
	return 0
}

func (x *DnsGroupMember) GetCurrent() bool {
	if x != nil {
		return x.Current
	}
	return false
}

func (x *DnsGroupMember) GetLastRttMs() uint32 {
	if x != nil {
		return x.LastRttMs
	}
	return 0
}

type DnsGroupState struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Tag           string                 `protobuf:"bytes,1,opt,name=tag,proto3" json:"tag,omitempty"`
	Mode          string                 `protobuf:"bytes,2,opt,name=mode,proto3" json:"mode,omitempty"`
	Current       string                 `protobuf:"bytes,3,opt,name=current,proto3" json:"current,omitempty"`
	Members       []*DnsGroupMember      `protobuf:"bytes,6,rep,name=members,proto3" json:"members,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *DnsGroupState) Reset() {
	*x = DnsGroupState{}
	mi := &file_daemon_started_service_proto_msgTypes[136]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *DnsGroupState) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*DnsGroupState) ProtoMessage() {}

func (x *DnsGroupState) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[136]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use DnsGroupState.ProtoReflect.Descriptor instead.
func (*DnsGroupState) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{136}
}

func (x *DnsGroupState) GetTag() string {
	if x != nil {
		return x.Tag
	}
	return ""
}

func (x *DnsGroupState) GetMode() string {
	if x != nil {
		return x.Mode
	}
	return ""
}

func (x *DnsGroupState) GetCurrent() string {
	if x != nil {
		return x.Current
	}
	return ""
}

func (x *DnsGroupState) GetMembers() []*DnsGroupMember {
	if x != nil {
		return x.Members
	}
	return nil
}

type DnsGroupList struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Groups        []*DnsGroupState       `protobuf:"bytes,1,rep,name=groups,proto3" json:"groups,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *DnsGroupList) Reset() {
	*x = DnsGroupList{}
	mi := &file_daemon_started_service_proto_msgTypes[137]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *DnsGroupList) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*DnsGroupList) ProtoMessage() {}

func (x *DnsGroupList) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[137]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use DnsGroupList.ProtoReflect.Descriptor instead.
func (*DnsGroupList) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{137}
}

func (x *DnsGroupList) GetGroups() []*DnsGroupState {
	if x != nil {
		return x.Groups
	}
	return nil
}

// SPEC 037 — the canonical serialization of the options the running box was actually
// built from: post-override (tun AutoRedirect/packages, injected OOM-killer service),
// re-marshaled from the parsed struct. NOT byte-identical to the profile text the client
// sent (field order, omitempty, [] -> null normalization) — compare semantically, not
// textually. Serialized once at service start; this is a cheap string handoff.
type RunningConfig struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Content       string                 `protobuf:"bytes,1,opt,name=content,proto3" json:"content,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *RunningConfig) Reset() {
	*x = RunningConfig{}
	mi := &file_daemon_started_service_proto_msgTypes[138]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *RunningConfig) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*RunningConfig) ProtoMessage() {}

func (x *RunningConfig) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[138]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use RunningConfig.ProtoReflect.Descriptor instead.
func (*RunningConfig) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{138}
}

func (x *RunningConfig) GetContent() string {
	if x != nil {
		return x.Content
	}
	return ""
}

// SPEC 165 — the config after the lx pre-pass (chain rewrite, path-MTU
// alignment, lx.detour written out) is RunningConfig from GetEffectiveConfig.
// GetOutboundConfig returns one node: `content` is a JSON object
// {"tag", "original", "effective", "changes"} — original as GetRunningConfig
// has it, effective as GetEffectiveConfig has it, changes in the order they
// were made; a chain hop has only effective. Tags of outbounds, endpoints,
// hops and groups are accepted; an unknown tag is NotFound.
type GetOutboundConfigRequest struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Tag           string                 `protobuf:"bytes,1,opt,name=tag,proto3" json:"tag,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *GetOutboundConfigRequest) Reset() {
	*x = GetOutboundConfigRequest{}
	mi := &file_daemon_started_service_proto_msgTypes[139]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *GetOutboundConfigRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*GetOutboundConfigRequest) ProtoMessage() {}

func (x *GetOutboundConfigRequest) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[139]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use GetOutboundConfigRequest.ProtoReflect.Descriptor instead.
func (*GetOutboundConfigRequest) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{139}
}

func (x *GetOutboundConfigRequest) GetTag() string {
	if x != nil {
		return x.Tag
	}
	return ""
}

type OutboundConfig struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Content       string                 `protobuf:"bytes,1,opt,name=content,proto3" json:"content,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *OutboundConfig) Reset() {
	*x = OutboundConfig{}
	mi := &file_daemon_started_service_proto_msgTypes[140]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *OutboundConfig) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*OutboundConfig) ProtoMessage() {}

func (x *OutboundConfig) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[140]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use OutboundConfig.ProtoReflect.Descriptor instead.
func (*OutboundConfig) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{140}
}

func (x *OutboundConfig) GetContent() string {
	if x != nil {
		return x.Content
	}
	return ""
}

// SPEC 073 / 165 — state of one `chain` outbound by tag: per position the
// resolved node (`now`; `transparent` = direct at position >= 1 passes the
// dial to the hop below), the runtime toggle and the errors of its hop.
type GetChainStatusRequest struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Tag           string                 `protobuf:"bytes,1,opt,name=tag,proto3" json:"tag,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *GetChainStatusRequest) Reset() {
	*x = GetChainStatusRequest{}
	mi := &file_daemon_started_service_proto_msgTypes[141]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *GetChainStatusRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*GetChainStatusRequest) ProtoMessage() {}

func (x *GetChainStatusRequest) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[141]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use GetChainStatusRequest.ProtoReflect.Descriptor instead.
func (*GetChainStatusRequest) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{141}
}

func (x *GetChainStatusRequest) GetTag() string {
	if x != nil {
		return x.Tag
	}
	return ""
}

type ChainPosition struct {
	state       protoimpl.MessageState `protogen:"open.v1"`
	Tag         string                 `protobuf:"bytes,1,opt,name=tag,proto3" json:"tag,omitempty"`
	IsGroup     bool                   `protobuf:"varint,2,opt,name=isGroup,proto3" json:"isGroup,omitempty"`
	Now         string                 `protobuf:"bytes,3,opt,name=now,proto3" json:"now,omitempty"`
	Transparent bool                   `protobuf:"varint,4,opt,name=transparent,proto3" json:"transparent,omitempty"`
	Errors      int64                  `protobuf:"varint,5,opt,name=errors,proto3" json:"errors,omitempty"`
	// SPEC 075 — runtime toggle: the position is excluded from the path (`now`
	// stays filled so diagnostics can show WHAT is disabled).
	Disabled      bool `protobuf:"varint,7,opt,name=disabled,proto3" json:"disabled,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *ChainPosition) Reset() {
	*x = ChainPosition{}
	mi := &file_daemon_started_service_proto_msgTypes[142]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ChainPosition) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ChainPosition) ProtoMessage() {}

func (x *ChainPosition) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[142]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use ChainPosition.ProtoReflect.Descriptor instead.
func (*ChainPosition) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{142}
}

func (x *ChainPosition) GetTag() string {
	if x != nil {
		return x.Tag
	}
	return ""
}

func (x *ChainPosition) GetIsGroup() bool {
	if x != nil {
		return x.IsGroup
	}
	return false
}

func (x *ChainPosition) GetNow() string {
	if x != nil {
		return x.Now
	}
	return ""
}

func (x *ChainPosition) GetTransparent() bool {
	if x != nil {
		return x.Transparent
	}
	return false
}

func (x *ChainPosition) GetErrors() int64 {
	if x != nil {
		return x.Errors
	}
	return 0
}

func (x *ChainPosition) GetDisabled() bool {
	if x != nil {
		return x.Disabled
	}
	return false
}

type ChainState struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Tag           string                 `protobuf:"bytes,1,opt,name=tag,proto3" json:"tag,omitempty"`
	Positions     []*ChainPosition       `protobuf:"bytes,2,rep,name=positions,proto3" json:"positions,omitempty"`
	Dials         int64                  `protobuf:"varint,3,opt,name=dials,proto3" json:"dials,omitempty"`
	Errors        int64                  `protobuf:"varint,4,opt,name=errors,proto3" json:"errors,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *ChainState) Reset() {
	*x = ChainState{}
	mi := &file_daemon_started_service_proto_msgTypes[143]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ChainState) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ChainState) ProtoMessage() {}

func (x *ChainState) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[143]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use ChainState.ProtoReflect.Descriptor instead.
func (*ChainState) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{143}
}

func (x *ChainState) GetTag() string {
	if x != nil {
		return x.Tag
	}
	return ""
}

func (x *ChainState) GetPositions() []*ChainPosition {
	if x != nil {
		return x.Positions
	}
	return nil
}

func (x *ChainState) GetDials() int64 {
	if x != nil {
		return x.Dials
	}
	return 0
}

func (x *ChainState) GetErrors() int64 {
	if x != nil {
		return x.Errors
	}
	return 0
}

// SPEC 075 — runtime enable/disable of one chain position (packet order,
// 0 = entry). Any combination is valid: all positions disabled degenerates the
// chain into direct. Status errors: unknown chain, index out of range,
// service stopped.
type SetChainPositionEnabledRequest struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	ChainTag      string                 `protobuf:"bytes,1,opt,name=chainTag,proto3" json:"chainTag,omitempty"`
	Position      int32                  `protobuf:"varint,2,opt,name=position,proto3" json:"position,omitempty"`
	Enabled       bool                   `protobuf:"varint,3,opt,name=enabled,proto3" json:"enabled,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *SetChainPositionEnabledRequest) Reset() {
	*x = SetChainPositionEnabledRequest{}
	mi := &file_daemon_started_service_proto_msgTypes[144]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *SetChainPositionEnabledRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*SetChainPositionEnabledRequest) ProtoMessage() {}

func (x *SetChainPositionEnabledRequest) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[144]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use SetChainPositionEnabledRequest.ProtoReflect.Descriptor instead.
func (*SetChainPositionEnabledRequest) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{144}
}

func (x *SetChainPositionEnabledRequest) GetChainTag() string {
	if x != nil {
		return x.ChainTag
	}
	return ""
}

func (x *SetChainPositionEnabledRequest) GetPosition() int32 {
	if x != nil {
		return x.Position
	}
	return 0
}

func (x *SetChainPositionEnabledRequest) GetEnabled() bool {
	if x != nil {
		return x.Enabled
	}
	return false
}

type SetChainPositionEnabledResponse struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *SetChainPositionEnabledResponse) Reset() {
	*x = SetChainPositionEnabledResponse{}
	mi := &file_daemon_started_service_proto_msgTypes[145]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *SetChainPositionEnabledResponse) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*SetChainPositionEnabledResponse) ProtoMessage() {}

func (x *SetChainPositionEnabledResponse) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[145]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use SetChainPositionEnabledResponse.ProtoReflect.Descriptor instead.
func (*SetChainPositionEnabledResponse) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{145}
}

// SPEC 106 — manual on/off switch of a WG/AWG endpoint. Disable brings the
// device down (established flows are cut) and refuses every dial; enable wakes
// a suspended device, a torn-down or never-built one is built by the next
// dial. Not persisted: a reload starts every endpoint enabled.
type SetEndpointEnabledRequest struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Tag           string                 `protobuf:"bytes,1,opt,name=tag,proto3" json:"tag,omitempty"`
	Enabled       bool                   `protobuf:"varint,2,opt,name=enabled,proto3" json:"enabled,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *SetEndpointEnabledRequest) Reset() {
	*x = SetEndpointEnabledRequest{}
	mi := &file_daemon_started_service_proto_msgTypes[146]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *SetEndpointEnabledRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*SetEndpointEnabledRequest) ProtoMessage() {}

func (x *SetEndpointEnabledRequest) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[146]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use SetEndpointEnabledRequest.ProtoReflect.Descriptor instead.
func (*SetEndpointEnabledRequest) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{146}
}

func (x *SetEndpointEnabledRequest) GetTag() string {
	if x != nil {
		return x.Tag
	}
	return ""
}

func (x *SetEndpointEnabledRequest) GetEnabled() bool {
	if x != nil {
		return x.Enabled
	}
	return false
}

type SetEndpointEnabledResponse struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	State         string                 `protobuf:"bytes,1,opt,name=state,proto3" json:"state,omitempty"` // GroupItem.endpointState after the call
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *SetEndpointEnabledResponse) Reset() {
	*x = SetEndpointEnabledResponse{}
	mi := &file_daemon_started_service_proto_msgTypes[147]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *SetEndpointEnabledResponse) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*SetEndpointEnabledResponse) ProtoMessage() {}

func (x *SetEndpointEnabledResponse) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[147]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use SetEndpointEnabledResponse.ProtoReflect.Descriptor instead.
func (*SetEndpointEnabledResponse) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{147}
}

func (x *SetEndpointEnabledResponse) GetState() string {
	if x != nil {
		return x.State
	}
	return ""
}

// lx: SPEC 149 — login of a Tailscale endpoint on the running backend, the way
// the endpoint start does it. An empty authKey starts an interactive login
// (AuthURL in the status). Refused for a logged-in or disabled node; a
// rejected key shows in the backend state and health, as at start.
type TailscaleLoginRequest struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	EndpointTag   string                 `protobuf:"bytes,1,opt,name=endpointTag,proto3" json:"endpointTag,omitempty"`
	AuthKey       string                 `protobuf:"bytes,2,opt,name=authKey,proto3" json:"authKey,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *TailscaleLoginRequest) Reset() {
	*x = TailscaleLoginRequest{}
	mi := &file_daemon_started_service_proto_msgTypes[148]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *TailscaleLoginRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*TailscaleLoginRequest) ProtoMessage() {}

func (x *TailscaleLoginRequest) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[148]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use TailscaleLoginRequest.ProtoReflect.Descriptor instead.
func (*TailscaleLoginRequest) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{148}
}

func (x *TailscaleLoginRequest) GetEndpointTag() string {
	if x != nil {
		return x.EndpointTag
	}
	return ""
}

func (x *TailscaleLoginRequest) GetAuthKey() string {
	if x != nil {
		return x.AuthKey
	}
	return ""
}

// One WireGuard peer of a WG/AWG endpoint. Raw facts, no "connected" verdict:
// the consumer derives liveness from lastHandshakeUnix. lx: SPEC 114.
type PeerStatus struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// Base64, as public_key in the config — the peer identity.
	PublicKey string `protobuf:"bytes,1,opt,name=publicKey,proto3" json:"publicKey,omitempty"`
	// Current remote ip:port: configured, or learned from the peer's packets
	// (server side, roaming). Last known address; empty until known.
	Endpoint string `protobuf:"bytes,2,opt,name=endpoint,proto3" json:"endpoint,omitempty"`
	// Unix seconds of the last completed handshake of the current session; 0 =
	// none yet. A session starts at the device build and at every Up after a
	// Down (enable, wake from sleep, network wake); an older handshake belongs
	// to destroyed keys and is not reported (SPEC 145).
	LastHandshakeUnix int64 `protobuf:"varint,3,opt,name=lastHandshakeUnix,proto3" json:"lastHandshakeUnix,omitempty"`
	// Device totals since it was built, service traffic included.
	RxBytes int64 `protobuf:"varint,4,opt,name=rxBytes,proto3" json:"rxBytes,omitempty"`
	TxBytes int64 `protobuf:"varint,5,opt,name=txBytes,proto3" json:"txBytes,omitempty"`
	// Since the start of the current session (SPEC 145).
	SessionRxBytes int64 `protobuf:"varint,6,opt,name=sessionRxBytes,proto3" json:"sessionRxBytes,omitempty"`
	SessionTxBytes int64 `protobuf:"varint,7,opt,name=sessionTxBytes,proto3" json:"sessionTxBytes,omitempty"`
	unknownFields  protoimpl.UnknownFields
	sizeCache      protoimpl.SizeCache
}

func (x *PeerStatus) Reset() {
	*x = PeerStatus{}
	mi := &file_daemon_started_service_proto_msgTypes[149]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *PeerStatus) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*PeerStatus) ProtoMessage() {}

func (x *PeerStatus) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[149]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use PeerStatus.ProtoReflect.Descriptor instead.
func (*PeerStatus) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{149}
}

func (x *PeerStatus) GetPublicKey() string {
	if x != nil {
		return x.PublicKey
	}
	return ""
}

func (x *PeerStatus) GetEndpoint() string {
	if x != nil {
		return x.Endpoint
	}
	return ""
}

func (x *PeerStatus) GetLastHandshakeUnix() int64 {
	if x != nil {
		return x.LastHandshakeUnix
	}
	return 0
}

func (x *PeerStatus) GetRxBytes() int64 {
	if x != nil {
		return x.RxBytes
	}
	return 0
}

func (x *PeerStatus) GetTxBytes() int64 {
	if x != nil {
		return x.TxBytes
	}
	return 0
}

func (x *PeerStatus) GetSessionRxBytes() int64 {
	if x != nil {
		return x.SessionRxBytes
	}
	return 0
}

func (x *PeerStatus) GetSessionTxBytes() int64 {
	if x != nil {
		return x.SessionTxBytes
	}
	return 0
}

// SPEC 114 — status snapshot of one WG/AWG endpoint: device state and peers in
// one answer, so an empty peer list is explained by endpointState without a
// second call. Never builds or wakes a device.
type WireGuardStatusRequest struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Tag           string                 `protobuf:"bytes,1,opt,name=tag,proto3" json:"tag,omitempty"` // endpoint tag, as in the config
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *WireGuardStatusRequest) Reset() {
	*x = WireGuardStatusRequest{}
	mi := &file_daemon_started_service_proto_msgTypes[150]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *WireGuardStatusRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*WireGuardStatusRequest) ProtoMessage() {}

func (x *WireGuardStatusRequest) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[150]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use WireGuardStatusRequest.ProtoReflect.Descriptor instead.
func (*WireGuardStatusRequest) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{150}
}

func (x *WireGuardStatusRequest) GetTag() string {
	if x != nil {
		return x.Tag
	}
	return ""
}

type WireGuardEndpointStatus struct {
	state       protoimpl.MessageState `protogen:"open.v1"`
	EndpointTag string                 `protobuf:"bytes,1,opt,name=endpointTag,proto3" json:"endpointTag,omitempty"`
	// never_built / building / up / asleep / torn_down / down / disabled — the
	// same value as GroupItem.endpointState.
	EndpointState string `protobuf:"bytes,2,opt,name=endpointState,proto3" json:"endpointState,omitempty"`
	// Seconds since the last dial through the endpoint; 0 while active.
	IdleSinceSeconds int64 `protobuf:"varint,3,opt,name=idleSinceSeconds,proto3" json:"idleSinceSeconds,omitempty"`
	// Config order; empty while there is no device (see endpointState).
	Peers         []*PeerStatus `protobuf:"bytes,4,rep,name=peers,proto3" json:"peers,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *WireGuardEndpointStatus) Reset() {
	*x = WireGuardEndpointStatus{}
	mi := &file_daemon_started_service_proto_msgTypes[151]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *WireGuardEndpointStatus) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*WireGuardEndpointStatus) ProtoMessage() {}

func (x *WireGuardEndpointStatus) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[151]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use WireGuardEndpointStatus.ProtoReflect.Descriptor instead.
func (*WireGuardEndpointStatus) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{151}
}

func (x *WireGuardEndpointStatus) GetEndpointTag() string {
	if x != nil {
		return x.EndpointTag
	}
	return ""
}

func (x *WireGuardEndpointStatus) GetEndpointState() string {
	if x != nil {
		return x.EndpointState
	}
	return ""
}

func (x *WireGuardEndpointStatus) GetIdleSinceSeconds() int64 {
	if x != nil {
		return x.IdleSinceSeconds
	}
	return 0
}

func (x *WireGuardEndpointStatus) GetPeers() []*PeerStatus {
	if x != nil {
		return x.Peers
	}
	return nil
}

// SPEC 203 — status snapshot of one masque-client endpoint. Never opens or
// wakes the tunnel.
type MasqueStatusRequest struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Tag           string                 `protobuf:"bytes,1,opt,name=tag,proto3" json:"tag,omitempty"` // endpoint tag, as in the config
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *MasqueStatusRequest) Reset() {
	*x = MasqueStatusRequest{}
	mi := &file_daemon_started_service_proto_msgTypes[152]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *MasqueStatusRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*MasqueStatusRequest) ProtoMessage() {}

func (x *MasqueStatusRequest) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[152]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use MasqueStatusRequest.ProtoReflect.Descriptor instead.
func (*MasqueStatusRequest) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{152}
}

func (x *MasqueStatusRequest) GetTag() string {
	if x != nil {
		return x.Tag
	}
	return ""
}

type MasqueEndpointStatus struct {
	state       protoimpl.MessageState `protogen:"open.v1"`
	EndpointTag string                 `protobuf:"bytes,1,opt,name=endpointTag,proto3" json:"endpointTag,omitempty"`
	// connecting / up / down / asleep. down: the last attempt failed and the
	// next one waits for its pause. asleep: paused by lx.masque.idle_timeout or
	// as an unused on_demand endpoint; the next use opens the tunnel.
	State string `protobuf:"bytes,2,opt,name=state,proto3" json:"state,omitempty"`
	// HTTP version carrying the tunnel: h3, h2 or h1; empty unless state is up.
	Transport string `protobuf:"bytes,3,opt,name=transport,proto3" json:"transport,omitempty"`
	// Unix seconds when the current tunnel was opened; 0 unless state is up.
	ConnectedSinceUnix int64 `protobuf:"varint,4,opt,name=connectedSinceUnix,proto3" json:"connectedSinceUnix,omitempty"`
	// The last failed attempt or the last break of an open tunnel, and its Unix
	// seconds; empty and 0 when there was none. Stays after a successful attempt.
	// A pause or a reconnect the core itself orders is not a failure.
	LastError     string `protobuf:"bytes,5,opt,name=lastError,proto3" json:"lastError,omitempty"`
	LastErrorUnix int64  `protobuf:"varint,6,opt,name=lastErrorUnix,proto3" json:"lastErrorUnix,omitempty"`
	// Why HTTP/3 last gave way to HTTP/2 (version unset): the tunnel may be up
	// over h2 with no lastError at all. Stays like lastError.
	Http3Error     string `protobuf:"bytes,7,opt,name=http3Error,proto3" json:"http3Error,omitempty"`
	Http3ErrorUnix int64  `protobuf:"varint,8,opt,name=http3ErrorUnix,proto3" json:"http3ErrorUnix,omitempty"`
	// SPEC 204 — tag of the node the current tunnel was opened through
	// (handshake.detour); empty without the key and unless state is up.
	HandshakeDetour string `protobuf:"bytes,9,opt,name=handshakeDetour,proto3" json:"handshakeDetour,omitempty"`
	// SPEC 204 — how the last opening went through that node; an opening that goes
	// on at once after UDP has failed keeps its "failed". While state is connecting
	// these four fields are of the opening that runs, and empty before it has begun.
	// Over its UDP: empty (not tried), ok (the server opened the tunnel), failed (it
	// did not, or the move from it got no answer and the opening went on through
	// the temporary tunnel).
	HandshakeDetourUDP string `protobuf:"bytes,10,opt,name=handshakeDetourUDP,proto3" json:"handshakeDetourUDP,omitempty"`
	// Through a temporary tunnel over HTTP/2: empty (not opened), failed (did not
	// open), open (opened, the server has not opened the main tunnel through it), ok.
	HandshakeDetourTunnel string `protobuf:"bytes,11,opt,name=handshakeDetourTunnel,proto3" json:"handshakeDetourTunnel,omitempty"`
	// The connection has moved to the direct line.
	HandshakeDetourMoved bool `protobuf:"varint,12,opt,name=handshakeDetourMoved,proto3" json:"handshakeDetourMoved,omitempty"`
	// Why that opening failed; empty while it runs and after one that succeeded.
	// helper: nothing opened through the node. no_udp: handshake.mode is h3 and UDP
	// through the node does not work. server_no_http2, server_no_http3: the address
	// of the server may not serve WARP over that version. handshake: the server has
	// not opened the tunnel for another reason. direct_line: the move to the direct
	// line.
	HandshakeDetourFailure string `protobuf:"bytes,13,opt,name=handshakeDetourFailure,proto3" json:"handshakeDetourFailure,omitempty"`
	// SPEC 204 — the step of the opening that runs. udp: the handshake over the UDP
	// of the node. tunnel: the temporary tunnel is being opened, or the handshake
	// goes through it. moving: the move to the direct line. Empty when
	// no opening runs: it has ended, well or not, or the key is absent.
	HandshakeDetourStage string `protobuf:"bytes,14,opt,name=handshakeDetourStage,proto3" json:"handshakeDetourStage,omitempty"`
	unknownFields        protoimpl.UnknownFields
	sizeCache            protoimpl.SizeCache
}

func (x *MasqueEndpointStatus) Reset() {
	*x = MasqueEndpointStatus{}
	mi := &file_daemon_started_service_proto_msgTypes[153]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *MasqueEndpointStatus) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*MasqueEndpointStatus) ProtoMessage() {}

func (x *MasqueEndpointStatus) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[153]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use MasqueEndpointStatus.ProtoReflect.Descriptor instead.
func (*MasqueEndpointStatus) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{153}
}

func (x *MasqueEndpointStatus) GetEndpointTag() string {
	if x != nil {
		return x.EndpointTag
	}
	return ""
}

func (x *MasqueEndpointStatus) GetState() string {
	if x != nil {
		return x.State
	}
	return ""
}

func (x *MasqueEndpointStatus) GetTransport() string {
	if x != nil {
		return x.Transport
	}
	return ""
}

func (x *MasqueEndpointStatus) GetConnectedSinceUnix() int64 {
	if x != nil {
		return x.ConnectedSinceUnix
	}
	return 0
}

func (x *MasqueEndpointStatus) GetLastError() string {
	if x != nil {
		return x.LastError
	}
	return ""
}

func (x *MasqueEndpointStatus) GetLastErrorUnix() int64 {
	if x != nil {
		return x.LastErrorUnix
	}
	return 0
}

func (x *MasqueEndpointStatus) GetHttp3Error() string {
	if x != nil {
		return x.Http3Error
	}
	return ""
}

func (x *MasqueEndpointStatus) GetHttp3ErrorUnix() int64 {
	if x != nil {
		return x.Http3ErrorUnix
	}
	return 0
}

func (x *MasqueEndpointStatus) GetHandshakeDetour() string {
	if x != nil {
		return x.HandshakeDetour
	}
	return ""
}

func (x *MasqueEndpointStatus) GetHandshakeDetourUDP() string {
	if x != nil {
		return x.HandshakeDetourUDP
	}
	return ""
}

func (x *MasqueEndpointStatus) GetHandshakeDetourTunnel() string {
	if x != nil {
		return x.HandshakeDetourTunnel
	}
	return ""
}

func (x *MasqueEndpointStatus) GetHandshakeDetourMoved() bool {
	if x != nil {
		return x.HandshakeDetourMoved
	}
	return false
}

func (x *MasqueEndpointStatus) GetHandshakeDetourFailure() string {
	if x != nil {
		return x.HandshakeDetourFailure
	}
	return ""
}

func (x *MasqueEndpointStatus) GetHandshakeDetourStage() string {
	if x != nil {
		return x.HandshakeDetourStage
	}
	return ""
}

// SPEC 115 — the same TailscaleEndpointStatus SubscribeTailscaleStatus streams,
// read on demand with a fresh backend snapshot (peer paths, handshakes, health).
type TailscaleStatusRequest struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	EndpointTag   string                 `protobuf:"bytes,1,opt,name=endpointTag,proto3" json:"endpointTag,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *TailscaleStatusRequest) Reset() {
	*x = TailscaleStatusRequest{}
	mi := &file_daemon_started_service_proto_msgTypes[154]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *TailscaleStatusRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*TailscaleStatusRequest) ProtoMessage() {}

func (x *TailscaleStatusRequest) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[154]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use TailscaleStatusRequest.ProtoReflect.Descriptor instead.
func (*TailscaleStatusRequest) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{154}
}

func (x *TailscaleStatusRequest) GetEndpointTag() string {
	if x != nil {
		return x.EndpointTag
	}
	return ""
}

// SPEC 164 — runtime control of an `impair` outbound. Requests and the
// status are JSON in the config's own schema, so the commands follow the
// outbound's keys without a proto change.
type SetImpairRequest struct {
	state       protoimpl.MessageState `protogen:"open.v1"`
	OutboundTag string                 `protobuf:"bytes,1,opt,name=outboundTag,proto3" json:"outboundTag,omitempty"`
	// One schedule entry without "at": {"link_params": {"outage": true,
	// "reset": true}}, {"link_params": {"profile": "lte-walk"}}, {"sublinks": []}.
	Entry         string `protobuf:"bytes,2,opt,name=entry,proto3" json:"entry,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *SetImpairRequest) Reset() {
	*x = SetImpairRequest{}
	mi := &file_daemon_started_service_proto_msgTypes[155]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *SetImpairRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*SetImpairRequest) ProtoMessage() {}

func (x *SetImpairRequest) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[155]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use SetImpairRequest.ProtoReflect.Descriptor instead.
func (*SetImpairRequest) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{155}
}

func (x *SetImpairRequest) GetOutboundTag() string {
	if x != nil {
		return x.OutboundTag
	}
	return ""
}

func (x *SetImpairRequest) GetEntry() string {
	if x != nil {
		return x.Entry
	}
	return ""
}

type ScheduleImpairRequest struct {
	state       protoimpl.MessageState `protogen:"open.v1"`
	OutboundTag string                 `protobuf:"bytes,1,opt,name=outboundTag,proto3" json:"outboundTag,omitempty"`
	// A "schedule" list; [] stops the schedule and restores the config's link.
	Entries string `protobuf:"bytes,2,opt,name=entries,proto3" json:"entries,omitempty"`
	// "now" (default) or "first_use": count from the next traffic.
	Start string `protobuf:"bytes,3,opt,name=start,proto3" json:"start,omitempty"`
	// The length of one round ("60s"): the schedule starts over every round;
	// empty: it runs once.
	Repeat        string `protobuf:"bytes,4,opt,name=repeat,proto3" json:"repeat,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *ScheduleImpairRequest) Reset() {
	*x = ScheduleImpairRequest{}
	mi := &file_daemon_started_service_proto_msgTypes[156]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ScheduleImpairRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ScheduleImpairRequest) ProtoMessage() {}

func (x *ScheduleImpairRequest) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[156]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use ScheduleImpairRequest.ProtoReflect.Descriptor instead.
func (*ScheduleImpairRequest) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{156}
}

func (x *ScheduleImpairRequest) GetOutboundTag() string {
	if x != nil {
		return x.OutboundTag
	}
	return ""
}

func (x *ScheduleImpairRequest) GetEntries() string {
	if x != nil {
		return x.Entries
	}
	return ""
}

func (x *ScheduleImpairRequest) GetStart() string {
	if x != nil {
		return x.Start
	}
	return ""
}

func (x *ScheduleImpairRequest) GetRepeat() string {
	if x != nil {
		return x.Repeat
	}
	return ""
}

type ImpairStatusRequest struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	OutboundTag   string                 `protobuf:"bytes,1,opt,name=outboundTag,proto3" json:"outboundTag,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *ImpairStatusRequest) Reset() {
	*x = ImpairStatusRequest{}
	mi := &file_daemon_started_service_proto_msgTypes[157]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ImpairStatusRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ImpairStatusRequest) ProtoMessage() {}

func (x *ImpairStatusRequest) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[157]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use ImpairStatusRequest.ProtoReflect.Descriptor instead.
func (*ImpairStatusRequest) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{157}
}

func (x *ImpairStatusRequest) GetOutboundTag() string {
	if x != nil {
		return x.OutboundTag
	}
	return ""
}

type ImpairStatus struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// {"tag", "link_params", "counters", "sublinks", "schedule"}, see
	// docs-lx/lx-impair.md.
	Json          string `protobuf:"bytes,1,opt,name=json,proto3" json:"json,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *ImpairStatus) Reset() {
	*x = ImpairStatus{}
	mi := &file_daemon_started_service_proto_msgTypes[158]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ImpairStatus) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ImpairStatus) ProtoMessage() {}

func (x *ImpairStatus) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[158]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use ImpairStatus.ProtoReflect.Descriptor instead.
func (*ImpairStatus) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{158}
}

func (x *ImpairStatus) GetJson() string {
	if x != nil {
		return x.Json
	}
	return ""
}

// SPEC 189 — what a reject rule did to a connection or a DNS query; identical
// refusals are merged into one entry.
type ConnectionRefusal struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	RuleIndex     uint32                 `protobuf:"varint,1,opt,name=ruleIndex,proto3" json:"ruleIndex,omitempty"` // position in route.rules, for network "dns" in dns.rules
	Method        string                 `protobuf:"bytes,2,opt,name=method,proto3" json:"method,omitempty"`        // reject: an answer of refusal; drop: silence
	Count         int64                  `protobuf:"varint,3,opt,name=count,proto3" json:"count,omitempty"`
	FirstAt       int64                  `protobuf:"varint,4,opt,name=firstAt,proto3" json:"firstAt,omitempty"` // unix milliseconds
	LastAt        int64                  `protobuf:"varint,5,opt,name=lastAt,proto3" json:"lastAt,omitempty"`
	QueryType     uint32                 `protobuf:"varint,6,opt,name=queryType,proto3" json:"queryType,omitempty"` // network "dns" only: the RR type
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *ConnectionRefusal) Reset() {
	*x = ConnectionRefusal{}
	mi := &file_daemon_started_service_proto_msgTypes[159]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ConnectionRefusal) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ConnectionRefusal) ProtoMessage() {}

func (x *ConnectionRefusal) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[159]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use ConnectionRefusal.ProtoReflect.Descriptor instead.
func (*ConnectionRefusal) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{159}
}

func (x *ConnectionRefusal) GetRuleIndex() uint32 {
	if x != nil {
		return x.RuleIndex
	}
	return 0
}

func (x *ConnectionRefusal) GetMethod() string {
	if x != nil {
		return x.Method
	}
	return ""
}

func (x *ConnectionRefusal) GetCount() int64 {
	if x != nil {
		return x.Count
	}
	return 0
}

func (x *ConnectionRefusal) GetFirstAt() int64 {
	if x != nil {
		return x.FirstAt
	}
	return 0
}

func (x *ConnectionRefusal) GetLastAt() int64 {
	if x != nil {
		return x.LastAt
	}
	return 0
}

func (x *ConnectionRefusal) GetQueryType() uint32 {
	if x != nil {
		return x.QueryType
	}
	return 0
}

// SPEC 139 §3.7 — a connection as the rules see it. Everything but target is
// optional: what is not set the core determines as for a real connection.
type MatchRouteRequest struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// Domain, address, host:port or URL. Case, spaces around, a dot at the end do
	// not matter; national letters are converted to xn--.
	Target  string                `protobuf:"bytes,1,opt,name=target,proto3" json:"target,omitempty"`
	Network string                `protobuf:"bytes,2,opt,name=network,proto3" json:"network,omitempty"` // "tcp" (default) or "udp"
	Port    uint32                `protobuf:"varint,3,opt,name=port,proto3" json:"port,omitempty"`      // 0: the port of target, else 443
	Source  *ConnectionTestSource `protobuf:"bytes,4,opt,name=source,proto3" json:"source,omitempty"`
	// First ask DNS the way an app does and match the address it gets: what a
	// connection through TUN looks like. Nothing changes for an address in target.
	AppDNS bool `protobuf:"varint,5,opt,name=appDNS,proto3" json:"appDNS,omitempty"`
	// The name of the connection when target is an address.
	Domain string `protobuf:"bytes,6,opt,name=domain,proto3" json:"domain,omitempty"`
	// What the sniffer would find, as in the rules; the sniffer does not run then.
	Protocol       string `protobuf:"bytes,7,opt,name=protocol,proto3" json:"protocol,omitempty"`
	Client         string `protobuf:"bytes,8,opt,name=client,proto3" json:"client,omitempty"`
	SourcePort     uint32 `protobuf:"varint,9,opt,name=sourcePort,proto3" json:"sourcePort,omitempty"` // 0: a random one
	SourceHostname string `protobuf:"bytes,10,opt,name=sourceHostname,proto3" json:"sourceHostname,omitempty"`
	User           string `protobuf:"bytes,11,opt,name=user,proto3" json:"user,omitempty"` // the system user of the program; "root" is also user_id 0
	unknownFields  protoimpl.UnknownFields
	sizeCache      protoimpl.SizeCache
}

func (x *MatchRouteRequest) Reset() {
	*x = MatchRouteRequest{}
	mi := &file_daemon_started_service_proto_msgTypes[160]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *MatchRouteRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*MatchRouteRequest) ProtoMessage() {}

func (x *MatchRouteRequest) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[160]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use MatchRouteRequest.ProtoReflect.Descriptor instead.
func (*MatchRouteRequest) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{160}
}

func (x *MatchRouteRequest) GetTarget() string {
	if x != nil {
		return x.Target
	}
	return ""
}

func (x *MatchRouteRequest) GetNetwork() string {
	if x != nil {
		return x.Network
	}
	return ""
}

func (x *MatchRouteRequest) GetPort() uint32 {
	if x != nil {
		return x.Port
	}
	return 0
}

func (x *MatchRouteRequest) GetSource() *ConnectionTestSource {
	if x != nil {
		return x.Source
	}
	return nil
}

func (x *MatchRouteRequest) GetAppDNS() bool {
	if x != nil {
		return x.AppDNS
	}
	return false
}

func (x *MatchRouteRequest) GetDomain() string {
	if x != nil {
		return x.Domain
	}
	return ""
}

func (x *MatchRouteRequest) GetProtocol() string {
	if x != nil {
		return x.Protocol
	}
	return ""
}

func (x *MatchRouteRequest) GetClient() string {
	if x != nil {
		return x.Client
	}
	return ""
}

func (x *MatchRouteRequest) GetSourcePort() uint32 {
	if x != nil {
		return x.SourcePort
	}
	return 0
}

func (x *MatchRouteRequest) GetSourceHostname() string {
	if x != nil {
		return x.SourceHostname
	}
	return ""
}

func (x *MatchRouteRequest) GetUser() string {
	if x != nil {
		return x.User
	}
	return ""
}

type MatchRouteNotEvaluated struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	RuleIndex     int32                  `protobuf:"varint,1,opt,name=ruleIndex,proto3" json:"ruleIndex,omitempty"`
	Rule          string                 `protobuf:"bytes,2,opt,name=rule,proto3" json:"rule,omitempty"`
	Reason        string                 `protobuf:"bytes,3,opt,name=reason,proto3" json:"reason,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *MatchRouteNotEvaluated) Reset() {
	*x = MatchRouteNotEvaluated{}
	mi := &file_daemon_started_service_proto_msgTypes[161]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *MatchRouteNotEvaluated) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*MatchRouteNotEvaluated) ProtoMessage() {}

func (x *MatchRouteNotEvaluated) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[161]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use MatchRouteNotEvaluated.ProtoReflect.Descriptor instead.
func (*MatchRouteNotEvaluated) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{161}
}

func (x *MatchRouteNotEvaluated) GetRuleIndex() int32 {
	if x != nil {
		return x.RuleIndex
	}
	return 0
}

func (x *MatchRouteNotEvaluated) GetRule() string {
	if x != nil {
		return x.Rule
	}
	return ""
}

func (x *MatchRouteNotEvaluated) GetReason() string {
	if x != nil {
		return x.Reason
	}
	return ""
}

type MatchRouteResponse struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// An invalid request (ruleIndex -1, no rule), or why the router would refuse
	// the connection at the rule named below. A reject rule is not an error.
	Error     string   `protobuf:"bytes,1,opt,name=error,proto3" json:"error,omitempty"`
	RuleIndex int32    `protobuf:"varint,2,opt,name=ruleIndex,proto3" json:"ruleIndex,omitempty"` // position in route.rules; -1: no rule matched, the final outbound
	Rule      string   `protobuf:"bytes,3,opt,name=rule,proto3" json:"rule,omitempty"`            // the description of the rule; "final"
	Action    string   `protobuf:"bytes,4,opt,name=action,proto3" json:"action,omitempty"`        // route, bypass, reject, hijack-dns; the action that failed with error
	Outbound  string   `protobuf:"bytes,5,opt,name=outbound,proto3" json:"outbound,omitempty"`    // named by the rule or by route.final
	Chain     []string `protobuf:"bytes,6,rep,name=chain,proto3" json:"chain,omitempty"`          // outbound and, through its groups, the node of this moment
	// The rule set by which the rule matched, the first one in the order of the
	// rule; empty when the rule matched by a condition of its own.
	RuleSet string `protobuf:"bytes,7,opt,name=ruleSet,proto3" json:"ruleSet,omitempty"`
	// Every rule set of the config that holds the target, in config order. A set
	// no rule uses is unloaded by the core and never listed.
	RuleSets  []string `protobuf:"bytes,8,rep,name=ruleSets,proto3" json:"ruleSets,omitempty"`
	Addresses []string `protobuf:"bytes,9,rep,name=addresses,proto3" json:"addresses,omitempty"` // from appDNS, else from a `resolve` rule
	// The appDNS query: the server that answered, the DNS rule ("final" without
	// one), and why there is no address. Matching goes on with the domain then.
	DnsServer string `protobuf:"bytes,10,opt,name=dnsServer,proto3" json:"dnsServer,omitempty"`
	DnsRule   string `protobuf:"bytes,11,opt,name=dnsRule,proto3" json:"dnsRule,omitempty"`
	DnsError  string `protobuf:"bytes,12,opt,name=dnsError,proto3" json:"dnsError,omitempty"`
	// Rules up to the matched one, itself included, whose outcome depends on
	// something unknown: the address of a domain, the name or the protocol.
	NotEvaluated  []*MatchRouteNotEvaluated `protobuf:"bytes,13,rep,name=notEvaluated,proto3" json:"notEvaluated,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *MatchRouteResponse) Reset() {
	*x = MatchRouteResponse{}
	mi := &file_daemon_started_service_proto_msgTypes[162]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *MatchRouteResponse) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*MatchRouteResponse) ProtoMessage() {}

func (x *MatchRouteResponse) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[162]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use MatchRouteResponse.ProtoReflect.Descriptor instead.
func (*MatchRouteResponse) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{162}
}

func (x *MatchRouteResponse) GetError() string {
	if x != nil {
		return x.Error
	}
	return ""
}

func (x *MatchRouteResponse) GetRuleIndex() int32 {
	if x != nil {
		return x.RuleIndex
	}
	return 0
}

func (x *MatchRouteResponse) GetRule() string {
	if x != nil {
		return x.Rule
	}
	return ""
}

func (x *MatchRouteResponse) GetAction() string {
	if x != nil {
		return x.Action
	}
	return ""
}

func (x *MatchRouteResponse) GetOutbound() string {
	if x != nil {
		return x.Outbound
	}
	return ""
}

func (x *MatchRouteResponse) GetChain() []string {
	if x != nil {
		return x.Chain
	}
	return nil
}

func (x *MatchRouteResponse) GetRuleSet() string {
	if x != nil {
		return x.RuleSet
	}
	return ""
}

func (x *MatchRouteResponse) GetRuleSets() []string {
	if x != nil {
		return x.RuleSets
	}
	return nil
}

func (x *MatchRouteResponse) GetAddresses() []string {
	if x != nil {
		return x.Addresses
	}
	return nil
}

func (x *MatchRouteResponse) GetDnsServer() string {
	if x != nil {
		return x.DnsServer
	}
	return ""
}

func (x *MatchRouteResponse) GetDnsRule() string {
	if x != nil {
		return x.DnsRule
	}
	return ""
}

func (x *MatchRouteResponse) GetDnsError() string {
	if x != nil {
		return x.DnsError
	}
	return ""
}

func (x *MatchRouteResponse) GetNotEvaluated() []*MatchRouteNotEvaluated {
	if x != nil {
		return x.NotEvaluated
	}
	return nil
}

type NetBirdStatusRequest struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	EndpointTag   string                 `protobuf:"bytes,1,opt,name=endpointTag,proto3" json:"endpointTag,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *NetBirdStatusRequest) Reset() {
	*x = NetBirdStatusRequest{}
	mi := &file_daemon_started_service_proto_msgTypes[163]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *NetBirdStatusRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*NetBirdStatusRequest) ProtoMessage() {}

func (x *NetBirdStatusRequest) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[163]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use NetBirdStatusRequest.ProtoReflect.Descriptor instead.
func (*NetBirdStatusRequest) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{163}
}

func (x *NetBirdStatusRequest) GetEndpointTag() string {
	if x != nil {
		return x.EndpointTag
	}
	return ""
}

type NetBirdEndpointStatus struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Status        *VPNEndpointStatus     `protobuf:"bytes,1,opt,name=status,proto3" json:"status,omitempty"`
	Self          *NetBirdPeer           `protobuf:"bytes,2,opt,name=self,proto3" json:"self,omitempty"`
	Peers         []*NetBirdPeer         `protobuf:"bytes,3,rep,name=peers,proto3" json:"peers,omitempty"`
	ExitNode      *NetBirdExitNodeStatus `protobuf:"bytes,4,opt,name=exitNode,proto3" json:"exitNode,omitempty"`
	ExitNodes     []*NetBirdNetwork      `protobuf:"bytes,5,rep,name=exitNodes,proto3" json:"exitNodes,omitempty"`
	Networks      []*NetBirdNetwork      `protobuf:"bytes,6,rep,name=networks,proto3" json:"networks,omitempty"`
	Registered    bool                   `protobuf:"varint,7,opt,name=registered,proto3" json:"registered,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *NetBirdEndpointStatus) Reset() {
	*x = NetBirdEndpointStatus{}
	mi := &file_daemon_started_service_proto_msgTypes[164]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *NetBirdEndpointStatus) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*NetBirdEndpointStatus) ProtoMessage() {}

func (x *NetBirdEndpointStatus) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[164]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use NetBirdEndpointStatus.ProtoReflect.Descriptor instead.
func (*NetBirdEndpointStatus) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{164}
}

func (x *NetBirdEndpointStatus) GetStatus() *VPNEndpointStatus {
	if x != nil {
		return x.Status
	}
	return nil
}

func (x *NetBirdEndpointStatus) GetSelf() *NetBirdPeer {
	if x != nil {
		return x.Self
	}
	return nil
}

func (x *NetBirdEndpointStatus) GetPeers() []*NetBirdPeer {
	if x != nil {
		return x.Peers
	}
	return nil
}

func (x *NetBirdEndpointStatus) GetExitNode() *NetBirdExitNodeStatus {
	if x != nil {
		return x.ExitNode
	}
	return nil
}

func (x *NetBirdEndpointStatus) GetExitNodes() []*NetBirdNetwork {
	if x != nil {
		return x.ExitNodes
	}
	return nil
}

func (x *NetBirdEndpointStatus) GetNetworks() []*NetBirdNetwork {
	if x != nil {
		return x.Networks
	}
	return nil
}

func (x *NetBirdEndpointStatus) GetRegistered() bool {
	if x != nil {
		return x.Registered
	}
	return false
}

type NetBirdPeer struct {
	state          protoimpl.MessageState `protogen:"open.v1"`
	PublicKey      string                 `protobuf:"bytes,1,opt,name=publicKey,proto3" json:"publicKey,omitempty"`
	HostName       string                 `protobuf:"bytes,2,opt,name=hostName,proto3" json:"hostName,omitempty"`
	Fqdn           string                 `protobuf:"bytes,3,opt,name=fqdn,proto3" json:"fqdn,omitempty"`
	AgentVersion   string                 `protobuf:"bytes,4,opt,name=agentVersion,proto3" json:"agentVersion,omitempty"`
	NetBirdIPs     []string               `protobuf:"bytes,5,rep,name=netBirdIPs,proto3" json:"netBirdIPs,omitempty"`
	Connection     string                 `protobuf:"bytes,6,opt,name=connection,proto3" json:"connection,omitempty"`
	Relayed        bool                   `protobuf:"varint,7,opt,name=relayed,proto3" json:"relayed,omitempty"`
	Endpoint       string                 `protobuf:"bytes,8,opt,name=endpoint,proto3" json:"endpoint,omitempty"`
	RelayServer    string                 `protobuf:"bytes,9,opt,name=relayServer,proto3" json:"relayServer,omitempty"`
	Expired        bool                   `protobuf:"varint,10,opt,name=expired,proto3" json:"expired,omitempty"`
	ExitNode       bool                   `protobuf:"varint,11,opt,name=exitNode,proto3" json:"exitNode,omitempty"`
	ExitNodeOption bool                   `protobuf:"varint,12,opt,name=exitNodeOption,proto3" json:"exitNodeOption,omitempty"`
	RxBytes        int64                  `protobuf:"varint,13,opt,name=rxBytes,proto3" json:"rxBytes,omitempty"`
	TxBytes        int64                  `protobuf:"varint,14,opt,name=txBytes,proto3" json:"txBytes,omitempty"`
	unknownFields  protoimpl.UnknownFields
	sizeCache      protoimpl.SizeCache
}

func (x *NetBirdPeer) Reset() {
	*x = NetBirdPeer{}
	mi := &file_daemon_started_service_proto_msgTypes[165]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *NetBirdPeer) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*NetBirdPeer) ProtoMessage() {}

func (x *NetBirdPeer) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[165]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use NetBirdPeer.ProtoReflect.Descriptor instead.
func (*NetBirdPeer) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{165}
}

func (x *NetBirdPeer) GetPublicKey() string {
	if x != nil {
		return x.PublicKey
	}
	return ""
}

func (x *NetBirdPeer) GetHostName() string {
	if x != nil {
		return x.HostName
	}
	return ""
}

func (x *NetBirdPeer) GetFqdn() string {
	if x != nil {
		return x.Fqdn
	}
	return ""
}

func (x *NetBirdPeer) GetAgentVersion() string {
	if x != nil {
		return x.AgentVersion
	}
	return ""
}

func (x *NetBirdPeer) GetNetBirdIPs() []string {
	if x != nil {
		return x.NetBirdIPs
	}
	return nil
}

func (x *NetBirdPeer) GetConnection() string {
	if x != nil {
		return x.Connection
	}
	return ""
}

func (x *NetBirdPeer) GetRelayed() bool {
	if x != nil {
		return x.Relayed
	}
	return false
}

func (x *NetBirdPeer) GetEndpoint() string {
	if x != nil {
		return x.Endpoint
	}
	return ""
}

func (x *NetBirdPeer) GetRelayServer() string {
	if x != nil {
		return x.RelayServer
	}
	return ""
}

func (x *NetBirdPeer) GetExpired() bool {
	if x != nil {
		return x.Expired
	}
	return false
}

func (x *NetBirdPeer) GetExitNode() bool {
	if x != nil {
		return x.ExitNode
	}
	return false
}

func (x *NetBirdPeer) GetExitNodeOption() bool {
	if x != nil {
		return x.ExitNodeOption
	}
	return false
}

func (x *NetBirdPeer) GetRxBytes() int64 {
	if x != nil {
		return x.RxBytes
	}
	return 0
}

func (x *NetBirdPeer) GetTxBytes() int64 {
	if x != nil {
		return x.TxBytes
	}
	return 0
}

type NetBirdExitNodeSelection struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Mode          string                 `protobuf:"bytes,1,opt,name=mode,proto3" json:"mode,omitempty"`
	NetworkID     string                 `protobuf:"bytes,2,opt,name=networkID,proto3" json:"networkID,omitempty"`
	PublicKey     string                 `protobuf:"bytes,3,opt,name=publicKey,proto3" json:"publicKey,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *NetBirdExitNodeSelection) Reset() {
	*x = NetBirdExitNodeSelection{}
	mi := &file_daemon_started_service_proto_msgTypes[166]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *NetBirdExitNodeSelection) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*NetBirdExitNodeSelection) ProtoMessage() {}

func (x *NetBirdExitNodeSelection) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[166]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use NetBirdExitNodeSelection.ProtoReflect.Descriptor instead.
func (*NetBirdExitNodeSelection) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{166}
}

func (x *NetBirdExitNodeSelection) GetMode() string {
	if x != nil {
		return x.Mode
	}
	return ""
}

func (x *NetBirdExitNodeSelection) GetNetworkID() string {
	if x != nil {
		return x.NetworkID
	}
	return ""
}

func (x *NetBirdExitNodeSelection) GetPublicKey() string {
	if x != nil {
		return x.PublicKey
	}
	return ""
}

type NetBirdExitNodeStatus struct {
	state           protoimpl.MessageState    `protogen:"open.v1"`
	Selection       *NetBirdExitNodeSelection `protobuf:"bytes,1,opt,name=selection,proto3" json:"selection,omitempty"`
	DefaultExitNode string                    `protobuf:"bytes,2,opt,name=defaultExitNode,proto3" json:"defaultExitNode,omitempty"`
	Ipv4            *NetBirdActiveExitNode    `protobuf:"bytes,3,opt,name=ipv4,proto3" json:"ipv4,omitempty"`
	Ipv6            *NetBirdActiveExitNode    `protobuf:"bytes,4,opt,name=ipv6,proto3" json:"ipv6,omitempty"`
	Error           string                    `protobuf:"bytes,5,opt,name=error,proto3" json:"error,omitempty"`
	unknownFields   protoimpl.UnknownFields
	sizeCache       protoimpl.SizeCache
}

func (x *NetBirdExitNodeStatus) Reset() {
	*x = NetBirdExitNodeStatus{}
	mi := &file_daemon_started_service_proto_msgTypes[167]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *NetBirdExitNodeStatus) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*NetBirdExitNodeStatus) ProtoMessage() {}

func (x *NetBirdExitNodeStatus) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[167]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use NetBirdExitNodeStatus.ProtoReflect.Descriptor instead.
func (*NetBirdExitNodeStatus) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{167}
}

func (x *NetBirdExitNodeStatus) GetSelection() *NetBirdExitNodeSelection {
	if x != nil {
		return x.Selection
	}
	return nil
}

func (x *NetBirdExitNodeStatus) GetDefaultExitNode() string {
	if x != nil {
		return x.DefaultExitNode
	}
	return ""
}

func (x *NetBirdExitNodeStatus) GetIpv4() *NetBirdActiveExitNode {
	if x != nil {
		return x.Ipv4
	}
	return nil
}

func (x *NetBirdExitNodeStatus) GetIpv6() *NetBirdActiveExitNode {
	if x != nil {
		return x.Ipv6
	}
	return nil
}

func (x *NetBirdExitNodeStatus) GetError() string {
	if x != nil {
		return x.Error
	}
	return ""
}

type NetBirdActiveExitNode struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	NetworkID     string                 `protobuf:"bytes,1,opt,name=networkID,proto3" json:"networkID,omitempty"`
	PublicKey     string                 `protobuf:"bytes,2,opt,name=publicKey,proto3" json:"publicKey,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *NetBirdActiveExitNode) Reset() {
	*x = NetBirdActiveExitNode{}
	mi := &file_daemon_started_service_proto_msgTypes[168]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *NetBirdActiveExitNode) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*NetBirdActiveExitNode) ProtoMessage() {}

func (x *NetBirdActiveExitNode) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[168]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use NetBirdActiveExitNode.ProtoReflect.Descriptor instead.
func (*NetBirdActiveExitNode) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{168}
}

func (x *NetBirdActiveExitNode) GetNetworkID() string {
	if x != nil {
		return x.NetworkID
	}
	return ""
}

func (x *NetBirdActiveExitNode) GetPublicKey() string {
	if x != nil {
		return x.PublicKey
	}
	return ""
}

type NetBirdNetwork struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Id            string                 `protobuf:"bytes,1,opt,name=id,proto3" json:"id,omitempty"`
	Enabled       bool                   `protobuf:"varint,2,opt,name=enabled,proto3" json:"enabled,omitempty"`
	Routes        []*NetBirdNetworkRoute `protobuf:"bytes,3,rep,name=routes,proto3" json:"routes,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *NetBirdNetwork) Reset() {
	*x = NetBirdNetwork{}
	mi := &file_daemon_started_service_proto_msgTypes[169]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *NetBirdNetwork) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*NetBirdNetwork) ProtoMessage() {}

func (x *NetBirdNetwork) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[169]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use NetBirdNetwork.ProtoReflect.Descriptor instead.
func (*NetBirdNetwork) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{169}
}

func (x *NetBirdNetwork) GetId() string {
	if x != nil {
		return x.Id
	}
	return ""
}

func (x *NetBirdNetwork) GetEnabled() bool {
	if x != nil {
		return x.Enabled
	}
	return false
}

func (x *NetBirdNetwork) GetRoutes() []*NetBirdNetworkRoute {
	if x != nil {
		return x.Routes
	}
	return nil
}

type NetBirdNetworkRoute struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Prefix        string                 `protobuf:"bytes,1,opt,name=prefix,proto3" json:"prefix,omitempty"`
	Domains       []string               `protobuf:"bytes,2,rep,name=domains,proto3" json:"domains,omitempty"`
	Addresses     []string               `protobuf:"bytes,3,rep,name=addresses,proto3" json:"addresses,omitempty"`
	Peers         []string               `protobuf:"bytes,4,rep,name=peers,proto3" json:"peers,omitempty"`
	ActivePeer    string                 `protobuf:"bytes,5,opt,name=activePeer,proto3" json:"activePeer,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *NetBirdNetworkRoute) Reset() {
	*x = NetBirdNetworkRoute{}
	mi := &file_daemon_started_service_proto_msgTypes[170]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *NetBirdNetworkRoute) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*NetBirdNetworkRoute) ProtoMessage() {}

func (x *NetBirdNetworkRoute) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[170]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use NetBirdNetworkRoute.ProtoReflect.Descriptor instead.
func (*NetBirdNetworkRoute) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{170}
}

func (x *NetBirdNetworkRoute) GetPrefix() string {
	if x != nil {
		return x.Prefix
	}
	return ""
}

func (x *NetBirdNetworkRoute) GetDomains() []string {
	if x != nil {
		return x.Domains
	}
	return nil
}

func (x *NetBirdNetworkRoute) GetAddresses() []string {
	if x != nil {
		return x.Addresses
	}
	return nil
}

func (x *NetBirdNetworkRoute) GetPeers() []string {
	if x != nil {
		return x.Peers
	}
	return nil
}

func (x *NetBirdNetworkRoute) GetActivePeer() string {
	if x != nil {
		return x.ActivePeer
	}
	return ""
}

type NetBirdPingRequest struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	EndpointTag   string                 `protobuf:"bytes,1,opt,name=endpointTag,proto3" json:"endpointTag,omitempty"`
	PublicKey     string                 `protobuf:"bytes,2,opt,name=publicKey,proto3" json:"publicKey,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *NetBirdPingRequest) Reset() {
	*x = NetBirdPingRequest{}
	mi := &file_daemon_started_service_proto_msgTypes[171]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *NetBirdPingRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*NetBirdPingRequest) ProtoMessage() {}

func (x *NetBirdPingRequest) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[171]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use NetBirdPingRequest.ProtoReflect.Descriptor instead.
func (*NetBirdPingRequest) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{171}
}

func (x *NetBirdPingRequest) GetEndpointTag() string {
	if x != nil {
		return x.EndpointTag
	}
	return ""
}

func (x *NetBirdPingRequest) GetPublicKey() string {
	if x != nil {
		return x.PublicKey
	}
	return ""
}

type NetBirdPingResponse struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	LatencyMs     float64                `protobuf:"fixed64,1,opt,name=latencyMs,proto3" json:"latencyMs,omitempty"`
	IsDirect      bool                   `protobuf:"varint,2,opt,name=isDirect,proto3" json:"isDirect,omitempty"`
	Endpoint      string                 `protobuf:"bytes,3,opt,name=endpoint,proto3" json:"endpoint,omitempty"`
	RelayServer   string                 `protobuf:"bytes,4,opt,name=relayServer,proto3" json:"relayServer,omitempty"`
	Error         string                 `protobuf:"bytes,5,opt,name=error,proto3" json:"error,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *NetBirdPingResponse) Reset() {
	*x = NetBirdPingResponse{}
	mi := &file_daemon_started_service_proto_msgTypes[172]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *NetBirdPingResponse) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*NetBirdPingResponse) ProtoMessage() {}

func (x *NetBirdPingResponse) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[172]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use NetBirdPingResponse.ProtoReflect.Descriptor instead.
func (*NetBirdPingResponse) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{172}
}

func (x *NetBirdPingResponse) GetLatencyMs() float64 {
	if x != nil {
		return x.LatencyMs
	}
	return 0
}

func (x *NetBirdPingResponse) GetIsDirect() bool {
	if x != nil {
		return x.IsDirect
	}
	return false
}

func (x *NetBirdPingResponse) GetEndpoint() string {
	if x != nil {
		return x.Endpoint
	}
	return ""
}

func (x *NetBirdPingResponse) GetRelayServer() string {
	if x != nil {
		return x.RelayServer
	}
	return ""
}

func (x *NetBirdPingResponse) GetError() string {
	if x != nil {
		return x.Error
	}
	return ""
}

type SetNetBirdExitNodeRequest struct {
	state         protoimpl.MessageState    `protogen:"open.v1"`
	EndpointTag   string                    `protobuf:"bytes,1,opt,name=endpointTag,proto3" json:"endpointTag,omitempty"`
	Selection     *NetBirdExitNodeSelection `protobuf:"bytes,2,opt,name=selection,proto3" json:"selection,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *SetNetBirdExitNodeRequest) Reset() {
	*x = SetNetBirdExitNodeRequest{}
	mi := &file_daemon_started_service_proto_msgTypes[173]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *SetNetBirdExitNodeRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*SetNetBirdExitNodeRequest) ProtoMessage() {}

func (x *SetNetBirdExitNodeRequest) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[173]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use SetNetBirdExitNodeRequest.ProtoReflect.Descriptor instead.
func (*SetNetBirdExitNodeRequest) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{173}
}

func (x *SetNetBirdExitNodeRequest) GetEndpointTag() string {
	if x != nil {
		return x.EndpointTag
	}
	return ""
}

func (x *SetNetBirdExitNodeRequest) GetSelection() *NetBirdExitNodeSelection {
	if x != nil {
		return x.Selection
	}
	return nil
}

type SetNetBirdNetworksRequest struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	EndpointTag   string                 `protobuf:"bytes,1,opt,name=endpointTag,proto3" json:"endpointTag,omitempty"`
	NetworkIDs    []string               `protobuf:"bytes,2,rep,name=networkIDs,proto3" json:"networkIDs,omitempty"`
	Enabled       bool                   `protobuf:"varint,3,opt,name=enabled,proto3" json:"enabled,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *SetNetBirdNetworksRequest) Reset() {
	*x = SetNetBirdNetworksRequest{}
	mi := &file_daemon_started_service_proto_msgTypes[174]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *SetNetBirdNetworksRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*SetNetBirdNetworksRequest) ProtoMessage() {}

func (x *SetNetBirdNetworksRequest) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[174]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use SetNetBirdNetworksRequest.ProtoReflect.Descriptor instead.
func (*SetNetBirdNetworksRequest) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{174}
}

func (x *SetNetBirdNetworksRequest) GetEndpointTag() string {
	if x != nil {
		return x.EndpointTag
	}
	return ""
}

func (x *SetNetBirdNetworksRequest) GetNetworkIDs() []string {
	if x != nil {
		return x.NetworkIDs
	}
	return nil
}

func (x *SetNetBirdNetworksRequest) GetEnabled() bool {
	if x != nil {
		return x.Enabled
	}
	return false
}

type NetBirdLoginRequest struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	EndpointTag   string                 `protobuf:"bytes,1,opt,name=endpointTag,proto3" json:"endpointTag,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *NetBirdLoginRequest) Reset() {
	*x = NetBirdLoginRequest{}
	mi := &file_daemon_started_service_proto_msgTypes[175]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *NetBirdLoginRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*NetBirdLoginRequest) ProtoMessage() {}

func (x *NetBirdLoginRequest) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[175]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use NetBirdLoginRequest.ProtoReflect.Descriptor instead.
func (*NetBirdLoginRequest) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{175}
}

func (x *NetBirdLoginRequest) GetEndpointTag() string {
	if x != nil {
		return x.EndpointTag
	}
	return ""
}

type NetBirdLogoutRequest struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	EndpointTag   string                 `protobuf:"bytes,1,opt,name=endpointTag,proto3" json:"endpointTag,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *NetBirdLogoutRequest) Reset() {
	*x = NetBirdLogoutRequest{}
	mi := &file_daemon_started_service_proto_msgTypes[176]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *NetBirdLogoutRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*NetBirdLogoutRequest) ProtoMessage() {}

func (x *NetBirdLogoutRequest) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[176]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use NetBirdLogoutRequest.ProtoReflect.Descriptor instead.
func (*NetBirdLogoutRequest) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{176}
}

func (x *NetBirdLogoutRequest) GetEndpointTag() string {
	if x != nil {
		return x.EndpointTag
	}
	return ""
}

type Log_Message struct {
	state   protoimpl.MessageState `protogen:"open.v1"`
	Level   LogLevel               `protobuf:"varint,1,opt,name=level,proto3,enum=daemon.LogLevel" json:"level,omitempty"`
	Message string                 `protobuf:"bytes,2,opt,name=message,proto3" json:"message,omitempty"`
	// lx:begin platform-log-entry — SPEC 192: message is the text alone,
	// without the colors and the prefixes upstream glues to it
	TimeUnixMilli            int64  `protobuf:"varint,100,opt,name=timeUnixMilli,proto3" json:"timeUnixMilli,omitempty"`                       // when the line was logged; 0 — a core without these fields, message is the glued string
	Tag                      string `protobuf:"bytes,101,opt,name=tag,proto3" json:"tag,omitempty"`                                            // the part of the core that logged it, may be empty
	ConnectionID             uint32 `protobuf:"varint,102,opt,name=connectionID,proto3" json:"connectionID,omitempty"`                         // 0 — the line belongs to no connection
	ConnectionStartUnixMilli int64  `protobuf:"varint,103,opt,name=connectionStartUnixMilli,proto3" json:"connectionStartUnixMilli,omitempty"` // when that connection began, 0 without one
	SinceStartMilli          int64  `protobuf:"varint,104,opt,name=sinceStartMilli,proto3" json:"sinceStartMilli,omitempty"`                   // from the start of the core to the line; 0 — the line did not come through the log of the core
	unknownFields            protoimpl.UnknownFields
	sizeCache                protoimpl.SizeCache
}

func (x *Log_Message) Reset() {
	*x = Log_Message{}
	mi := &file_daemon_started_service_proto_msgTypes[177]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *Log_Message) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*Log_Message) ProtoMessage() {}

func (x *Log_Message) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_started_service_proto_msgTypes[177]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use Log_Message.ProtoReflect.Descriptor instead.
func (*Log_Message) Descriptor() ([]byte, []int) {
	return file_daemon_started_service_proto_rawDescGZIP(), []int{3, 0}
}

func (x *Log_Message) GetLevel() LogLevel {
	if x != nil {
		return x.Level
	}
	return LogLevel_PANIC
}

func (x *Log_Message) GetMessage() string {
	if x != nil {
		return x.Message
	}
	return ""
}

func (x *Log_Message) GetTimeUnixMilli() int64 {
	if x != nil {
		return x.TimeUnixMilli
	}
	return 0
}

func (x *Log_Message) GetTag() string {
	if x != nil {
		return x.Tag
	}
	return ""
}

func (x *Log_Message) GetConnectionID() uint32 {
	if x != nil {
		return x.ConnectionID
	}
	return 0
}

func (x *Log_Message) GetConnectionStartUnixMilli() int64 {
	if x != nil {
		return x.ConnectionStartUnixMilli
	}
	return 0
}

func (x *Log_Message) GetSinceStartMilli() int64 {
	if x != nil {
		return x.SinceStartMilli
	}
	return 0
}

var File_daemon_started_service_proto protoreflect.FileDescriptor

const file_daemon_started_service_proto_rawDesc = "" +
	"\n" +
	"\x1cdaemon/started_service.proto\x12\x06daemon\x1a\x1bgoogle/protobuf/empty.proto\"C\n" +
	"\aVersion\x12\x18\n" +
	"\aversion\x18\x01 \x01(\tR\aversion\x12\x1e\n" +
	"\n" +
	"apiVersion\x18\x02 \x01(\x05R\n" +
	"apiVersion\"\xad\x01\n" +
	"\rServiceStatus\x122\n" +
	"\x06status\x18\x01 \x01(\x0e2\x1a.daemon.ServiceStatus.TypeR\x06status\x12\"\n" +
	"\ferrorMessage\x18\x02 \x01(\tR\ferrorMessage\"D\n" +
	"\x04Type\x12\b\n" +
	"\x04IDLE\x10\x00\x12\f\n" +
	"\bSTARTING\x10\x01\x12\v\n" +
	"\aSTARTED\x10\x02\x12\f\n" +
	"\bSTOPPING\x10\x03\x12\t\n" +
	"\x05FATAL\x10\x04\"4\n" +
	"\x16SubscribeStatusRequest\x12\x1a\n" +
	"\binterval\x18\x01 \x01(\x03R\binterval\"\xa8\x03\n" +
	"\x03Log\x12/\n" +
	"\bmessages\x18\x01 \x03(\v2\x13.daemon.Log.MessageR\bmessages\x12\x14\n" +
	"\x05reset\x18\x02 \x01(\bR\x05reset\x129\n" +
	"\fdefaultLevel\x18\x03 \x01(\x0e2\x10.daemon.LogLevelH\x00R\fdefaultLevel\x88\x01\x01\x1a\x8d\x02\n" +
	"\aMessage\x12&\n" +
	"\x05level\x18\x01 \x01(\x0e2\x10.daemon.LogLevelR\x05level\x12\x18\n" +
	"\amessage\x18\x02 \x01(\tR\amessage\x12$\n" +
	"\rtimeUnixMilli\x18d \x01(\x03R\rtimeUnixMilli\x12\x10\n" +
	"\x03tag\x18e \x01(\tR\x03tag\x12\"\n" +
	"\fconnectionID\x18f \x01(\rR\fconnectionID\x12:\n" +
	"\x18connectionStartUnixMilli\x18g \x01(\x03R\x18connectionStartUnixMilli\x12(\n" +
	"\x0fsinceStartMilli\x18h \x01(\x03R\x0fsinceStartMilliB\x0f\n" +
	"\r_defaultLevel\"9\n" +
	"\x0fDefaultLogLevel\x12&\n" +
	"\x05level\x18\x01 \x01(\x0e2\x10.daemon.LogLevelR\x05level\"\xdc\x02\n" +
	"\x06Status\x12\x16\n" +
	"\x06memory\x18\x01 \x01(\x04R\x06memory\x12\x1e\n" +
	"\n" +
	"goroutines\x18\x02 \x01(\x05R\n" +
	"goroutines\x12$\n" +
	"\rconnectionsIn\x18\x03 \x01(\x05R\rconnectionsIn\x12&\n" +
	"\x0econnectionsOut\x18\x04 \x01(\x05R\x0econnectionsOut\x12*\n" +
	"\x10trafficAvailable\x18\x05 \x01(\bR\x10trafficAvailable\x12\x16\n" +
	"\x06uplink\x18\x06 \x01(\x03R\x06uplink\x12\x1a\n" +
	"\bdownlink\x18\a \x01(\x03R\bdownlink\x12 \n" +
	"\vuplinkTotal\x18\b \x01(\x03R\vuplinkTotal\x12$\n" +
	"\rdownlinkTotal\x18\t \x01(\x03R\rdownlinkTotal\x12$\n" +
	"\rmemoryRuntime\x18\n" +
	" \x01(\x04R\rmemoryRuntime\"-\n" +
	"\x06Groups\x12#\n" +
	"\x05group\x18\x01 \x03(\v2\r.daemon.GroupR\x05group\"\x93\x04\n" +
	"\x05Group\x12\x10\n" +
	"\x03tag\x18\x01 \x01(\tR\x03tag\x12\x12\n" +
	"\x04type\x18\x02 \x01(\tR\x04type\x12\x1e\n" +
	"\n" +
	"selectable\x18\x03 \x01(\bR\n" +
	"selectable\x12\x1a\n" +
	"\bselected\x18\x04 \x01(\tR\bselected\x12\x1a\n" +
	"\bisExpand\x18\x05 \x01(\bR\bisExpand\x12'\n" +
	"\x05items\x18\x06 \x03(\v2\x11.daemon.GroupItemR\x05items\x12\x12\n" +
	"\x04mode\x18\a \x01(\tR\x04mode\x12!\n" +
	"\fselected_udp\x18\b \x01(\tR\vselectedUdp\x12\x1c\n" +
	"\ttolerance\x18\t \x01(\x05R\ttolerance\x12\x12\n" +
	"\x04hold\x18\n" +
	" \x01(\bR\x04hold\x12)\n" +
	"\x10interval_seconds\x18\v \x01(\x03R\x0fintervalSeconds\x12#\n" +
	"\rcheck_running\x18\f \x01(\bR\fcheckRunning\x12!\n" +
	"\fcheck_forced\x18\r \x01(\bR\vcheckForced\x12!\n" +
	"\fcheck_urgent\x18\x0e \x01(\bR\vcheckUrgent\x12&\n" +
	"\x0flast_check_time\x18\x0f \x01(\x03R\rlastCheckTime\x12\x1f\n" +
	"\vitems_total\x18\x10 \x01(\x05R\n" +
	"itemsTotal\x12\x1b\n" +
	"\tpool_size\x18\x11 \x01(\x05R\bpoolSize\"\xed\x01\n" +
	"\tGroupItem\x12\x10\n" +
	"\x03tag\x18\x01 \x01(\tR\x03tag\x12\x12\n" +
	"\x04type\x18\x02 \x01(\tR\x04type\x12 \n" +
	"\vurlTestTime\x18\x03 \x01(\x03R\vurlTestTime\x12\"\n" +
	"\furlTestDelay\x18\x04 \x01(\x05R\furlTestDelay\x12$\n" +
	"\rendpointState\x18\x05 \x01(\tR\rendpointState\x12*\n" +
	"\x10idleSinceSeconds\x18\x06 \x01(\x03R\x10idleSinceSeconds\x12\x1c\n" +
	"\tpenalties\x18\b \x01(\x05R\tpenaltiesJ\x04\b\a\x10\b\"2\n" +
	"\x0eURLTestRequest\x12 \n" +
	"\voutboundTag\x18\x01 \x01(\tR\voutboundTag\"U\n" +
	"\x15SelectOutboundRequest\x12\x1a\n" +
	"\bgroupTag\x18\x01 \x01(\tR\bgroupTag\x12 \n" +
	"\voutboundTag\x18\x02 \x01(\tR\voutboundTag\"O\n" +
	"\x15SetGroupExpandRequest\x12\x1a\n" +
	"\bgroupTag\x18\x01 \x01(\tR\bgroupTag\x12\x1a\n" +
	"\bisExpand\x18\x02 \x01(\bR\bisExpand\"\x1f\n" +
	"\tClashMode\x12\x12\n" +
	"\x04mode\x18\x03 \x01(\tR\x04mode\"O\n" +
	"\x0fClashModeStatus\x12\x1a\n" +
	"\bmodeList\x18\x01 \x03(\tR\bmodeList\x12 \n" +
	"\vcurrentMode\x18\x02 \x01(\tR\vcurrentMode\"a\n" +
	"\x1bSubscribeConnectionsRequest\x12\x1a\n" +
	"\binterval\x18\x01 \x01(\x03R\binterval\x12&\n" +
	"\x0eincludeRefused\x18d \x01(\bR\x0eincludeRefused\"\xea\x01\n" +
	"\x0fConnectionEvent\x12/\n" +
	"\x04type\x18\x01 \x01(\x0e2\x1b.daemon.ConnectionEventTypeR\x04type\x12\x0e\n" +
	"\x02id\x18\x02 \x01(\tR\x02id\x122\n" +
	"\n" +
	"connection\x18\x03 \x01(\v2\x12.daemon.ConnectionR\n" +
	"connection\x12 \n" +
	"\vuplinkDelta\x18\x04 \x01(\x03R\vuplinkDelta\x12$\n" +
	"\rdownlinkDelta\x18\x05 \x01(\x03R\rdownlinkDelta\x12\x1a\n" +
	"\bclosedAt\x18\x06 \x01(\x03R\bclosedAt\"\x83\x01\n" +
	"\x10ConnectionEvents\x12/\n" +
	"\x06events\x18\x01 \x03(\v2\x17.daemon.ConnectionEventR\x06events\x12\x14\n" +
	"\x05reset\x18\x02 \x01(\bR\x05reset\x12(\n" +
	"\x0frefusedIncluded\x18d \x01(\bR\x0frefusedIncluded\"\xea\x05\n" +
	"\n" +
	"Connection\x12\x0e\n" +
	"\x02id\x18\x01 \x01(\tR\x02id\x12\x18\n" +
	"\ainbound\x18\x02 \x01(\tR\ainbound\x12 \n" +
	"\vinboundType\x18\x03 \x01(\tR\vinboundType\x12\x1c\n" +
	"\tipVersion\x18\x04 \x01(\x05R\tipVersion\x12\x18\n" +
	"\anetwork\x18\x05 \x01(\tR\anetwork\x12\x16\n" +
	"\x06source\x18\x06 \x01(\tR\x06source\x12 \n" +
	"\vdestination\x18\a \x01(\tR\vdestination\x12\x16\n" +
	"\x06domain\x18\b \x01(\tR\x06domain\x12\x1a\n" +
	"\bprotocol\x18\t \x01(\tR\bprotocol\x12\x12\n" +
	"\x04user\x18\n" +
	" \x01(\tR\x04user\x12\"\n" +
	"\ffromOutbound\x18\v \x01(\tR\ffromOutbound\x12\x1c\n" +
	"\tcreatedAt\x18\f \x01(\x03R\tcreatedAt\x12\x1a\n" +
	"\bclosedAt\x18\r \x01(\x03R\bclosedAt\x12\x16\n" +
	"\x06uplink\x18\x0e \x01(\x03R\x06uplink\x12\x1a\n" +
	"\bdownlink\x18\x0f \x01(\x03R\bdownlink\x12 \n" +
	"\vuplinkTotal\x18\x10 \x01(\x03R\vuplinkTotal\x12$\n" +
	"\rdownlinkTotal\x18\x11 \x01(\x03R\rdownlinkTotal\x12\x12\n" +
	"\x04rule\x18\x12 \x01(\tR\x04rule\x12\x1a\n" +
	"\boutbound\x18\x13 \x01(\tR\boutbound\x12\"\n" +
	"\foutboundType\x18\x14 \x01(\tR\foutboundType\x12\x1c\n" +
	"\tchainList\x18\x15 \x03(\tR\tchainList\x125\n" +
	"\vprocessInfo\x18\x16 \x01(\v2\x13.daemon.ProcessInfoR\vprocessInfo\x12\x1e\n" +
	"\n" +
	"detourList\x18\x17 \x03(\tR\n" +
	"detourList\x123\n" +
	"\arefused\x18d \x01(\v2\x19.daemon.ConnectionRefusalR\arefused\"\xa5\x01\n" +
	"\vProcessInfo\x12\x1c\n" +
	"\tprocessId\x18\x01 \x01(\rR\tprocessId\x12\x16\n" +
	"\x06userId\x18\x02 \x01(\x05R\x06userId\x12\x1a\n" +
	"\buserName\x18\x03 \x01(\tR\buserName\x12 \n" +
	"\vprocessPath\x18\x04 \x01(\tR\vprocessPath\x12\"\n" +
	"\fpackageNames\x18\x05 \x03(\tR\fpackageNames\"(\n" +
	"\x16CloseConnectionRequest\x12\x0e\n" +
	"\x02id\x18\x01 \x01(\tR\x02id\"K\n" +
	"\x12DeprecatedWarnings\x125\n" +
	"\bwarnings\x18\x01 \x03(\v2\x19.daemon.DeprecatedWarningR\bwarnings\"\xed\x01\n" +
	"\x11DeprecatedWarning\x12\x18\n" +
	"\amessage\x18\x01 \x01(\tR\amessage\x12\x1c\n" +
	"\timpending\x18\x02 \x01(\bR\timpending\x12$\n" +
	"\rmigrationLink\x18\x03 \x01(\tR\rmigrationLink\x12 \n" +
	"\vdescription\x18\x04 \x01(\tR\vdescription\x12,\n" +
	"\x11deprecatedVersion\x18\x05 \x01(\tR\x11deprecatedVersion\x12*\n" +
	"\x10scheduledVersion\x18\x06 \x01(\tR\x10scheduledVersion\")\n" +
	"\tStartedAt\x12\x1c\n" +
	"\tstartedAt\x18\x01 \x01(\x03R\tstartedAt\"?\n" +
	"\fOutboundList\x12/\n" +
	"\toutbounds\x18\x01 \x03(\v2\x11.daemon.GroupItemR\toutbounds\"\xb7\x01\n" +
	"\x19NetworkQualityTestRequest\x12\x1c\n" +
	"\tconfigURL\x18\x01 \x01(\tR\tconfigURL\x12 \n" +
	"\voutboundTag\x18\x02 \x01(\tR\voutboundTag\x12\x16\n" +
	"\x06serial\x18\x03 \x01(\bR\x06serial\x12,\n" +
	"\x11maxRuntimeSeconds\x18\x04 \x01(\x05R\x11maxRuntimeSeconds\x12\x14\n" +
	"\x05http3\x18\x05 \x01(\bR\x05http3\"\x8e\x04\n" +
	"\x1aNetworkQualityTestProgress\x12\x14\n" +
	"\x05phase\x18\x01 \x01(\x05R\x05phase\x12*\n" +
	"\x10downloadCapacity\x18\x02 \x01(\x03R\x10downloadCapacity\x12&\n" +
	"\x0euploadCapacity\x18\x03 \x01(\x03R\x0euploadCapacity\x12 \n" +
	"\vdownloadRPM\x18\x04 \x01(\x05R\vdownloadRPM\x12\x1c\n" +
	"\tuploadRPM\x18\x05 \x01(\x05R\tuploadRPM\x12$\n" +
	"\ridleLatencyMs\x18\x06 \x01(\x05R\ridleLatencyMs\x12\x1c\n" +
	"\telapsedMs\x18\a \x01(\x03R\telapsedMs\x12\x18\n" +
	"\aisFinal\x18\b \x01(\bR\aisFinal\x12\x14\n" +
	"\x05error\x18\t \x01(\tR\x05error\x12:\n" +
	"\x18downloadCapacityAccuracy\x18\n" +
	" \x01(\x05R\x18downloadCapacityAccuracy\x126\n" +
	"\x16uploadCapacityAccuracy\x18\v \x01(\x05R\x16uploadCapacityAccuracy\x120\n" +
	"\x13downloadRPMAccuracy\x18\f \x01(\x05R\x13downloadRPMAccuracy\x12,\n" +
	"\x11uploadRPMAccuracy\x18\r \x01(\x05R\x11uploadRPMAccuracy\"K\n" +
	"\x0fSTUNTestRequest\x12\x16\n" +
	"\x06server\x18\x01 \x01(\tR\x06server\x12 \n" +
	"\voutboundTag\x18\x02 \x01(\tR\voutboundTag\"\x9d\x03\n" +
	"\x10STUNTestProgress\x12\x14\n" +
	"\x05phase\x18\x01 \x01(\x05R\x05phase\x12\"\n" +
	"\fexternalAddr\x18\x02 \x01(\tR\fexternalAddr\x12\x1c\n" +
	"\tlatencyMs\x18\x03 \x01(\x05R\tlatencyMs\x12\x1e\n" +
	"\n" +
	"natMapping\x18\x04 \x01(\x05R\n" +
	"natMapping\x12\"\n" +
	"\fnatFiltering\x18\x05 \x01(\x05R\fnatFiltering\x12\x18\n" +
	"\aisFinal\x18\x06 \x01(\bR\aisFinal\x12\x14\n" +
	"\x05error\x18\a \x01(\tR\x05error\x12*\n" +
	"\x10natTypeSupported\x18\b \x01(\bR\x10natTypeSupported\x121\n" +
	"\x05stage\x18d \x01(\v2\x1b.daemon.ConnectionTestStageR\x05stage\x12\x16\n" +
	"\x06routed\x18e \x01(\bR\x06routed\x12\x1c\n" +
	"\trootCause\x18f \x01(\rR\trootCause\x12(\n" +
	"\x0fstagesTruncated\x18g \x01(\bR\x0fstagesTruncated\"V\n" +
	"\x15TailscaleStatusUpdate\x12=\n" +
	"\tendpoints\x18\x01 \x03(\v2\x1f.daemon.TailscaleEndpointStatusR\tendpoints\"\xfb\x04\n" +
	"\x17TailscaleEndpointStatus\x12 \n" +
	"\vendpointTag\x18\x01 \x01(\tR\vendpointTag\x12\"\n" +
	"\fbackendState\x18\x02 \x01(\tR\fbackendState\x12\x1c\n" +
	"\tstateText\x18\x03 \x01(\tR\tstateText\x12\x18\n" +
	"\aauthURL\x18\x04 \x01(\tR\aauthURL\x12 \n" +
	"\vnetworkName\x18\x05 \x01(\tR\vnetworkName\x12&\n" +
	"\x0emagicDNSSuffix\x18\x06 \x01(\tR\x0emagicDNSSuffix\x12)\n" +
	"\x04self\x18\a \x01(\v2\x15.daemon.TailscalePeerR\x04self\x12:\n" +
	"\n" +
	"userGroups\x18\b \x03(\v2\x1a.daemon.TailscaleUserGroupR\n" +
	"userGroups\x121\n" +
	"\bexitNode\x18\t \x01(\v2\x15.daemon.TailscalePeerR\bexitNode\x12\x18\n" +
	"\akeyAuth\x18\n" +
	" \x01(\bR\akeyAuth\x12$\n" +
	"\rcanShareFiles\x18\v \x01(\bR\rcanShareFiles\x12*\n" +
	"\x10waitingFileCount\x18\f \x01(\x05R\x10waitingFileCount\x12.\n" +
	"\x12receivingFileCount\x18\r \x01(\x05R\x12receivingFileCount\x12(\n" +
	"\x0funreadFileCount\x18\x0e \x01(\x05R\x0funreadFileCount\x12 \n" +
	"\vcertDomains\x18\x0f \x03(\tR\vcertDomains\x12\x16\n" +
	"\x06health\x18\x10 \x03(\tR\x06health\"\xbf\x01\n" +
	"\x12TailscaleUserGroup\x12\x16\n" +
	"\x06userID\x18\x01 \x01(\x03R\x06userID\x12\x1c\n" +
	"\tloginName\x18\x02 \x01(\tR\tloginName\x12 \n" +
	"\vdisplayName\x18\x03 \x01(\tR\vdisplayName\x12$\n" +
	"\rprofilePicURL\x18\x04 \x01(\tR\rprofilePicURL\x12+\n" +
	"\x05peers\x18\x05 \x03(\v2\x15.daemon.TailscalePeerR\x05peers\"\xb4\x05\n" +
	"\rTailscalePeer\x12\x1a\n" +
	"\bhostName\x18\x01 \x01(\tR\bhostName\x12\x18\n" +
	"\adnsName\x18\x02 \x01(\tR\adnsName\x12\x0e\n" +
	"\x02os\x18\x03 \x01(\tR\x02os\x12\"\n" +
	"\ftailscaleIPs\x18\x04 \x03(\tR\ftailscaleIPs\x12\x16\n" +
	"\x06online\x18\x05 \x01(\bR\x06online\x12\x1a\n" +
	"\bexitNode\x18\x06 \x01(\bR\bexitNode\x12&\n" +
	"\x0eexitNodeOption\x18\a \x01(\bR\x0eexitNodeOption\x12\x16\n" +
	"\x06active\x18\b \x01(\bR\x06active\x12\x18\n" +
	"\arxBytes\x18\t \x01(\x03R\arxBytes\x12\x18\n" +
	"\atxBytes\x18\n" +
	" \x01(\x03R\atxBytes\x12\x1c\n" +
	"\tkeyExpiry\x18\v \x01(\x03R\tkeyExpiry\x12\x1a\n" +
	"\bstableID\x18\f \x01(\tR\bstableID\x12\x18\n" +
	"\aexpired\x18\r \x01(\bR\aexpired\x12 \n" +
	"\vsshHostKeys\x18\x0e \x03(\tR\vsshHostKeys\x12\x1e\n" +
	"\n" +
	"shareeNode\x18\x0f \x01(\bR\n" +
	"shareeNode\x12\x1a\n" +
	"\blastSeen\x18\x10 \x01(\x03R\blastSeen\x12(\n" +
	"\x0fcanReceiveFiles\x18\x11 \x01(\bR\x0fcanReceiveFiles\x12-\n" +
	"\x04path\x18\x12 \x01(\x0e2\x19.daemon.TailscalePeerPathR\x04path\x12\x1a\n" +
	"\bendpoint\x18\x13 \x01(\tR\bendpoint\x12\x1c\n" +
	"\tpeerRelay\x18\x14 \x01(\tR\tpeerRelay\x12&\n" +
	"\x0ederpRegionCode\x18\x15 \x01(\tR\x0ederpRegionCode\x12$\n" +
	"\rlastHandshake\x18\x16 \x01(\x03R\rlastHandshake\"P\n" +
	"\x14TailscalePingRequest\x12 \n" +
	"\vendpointTag\x18\x01 \x01(\tR\vendpointTag\x12\x16\n" +
	"\x06peerIP\x18\x02 \x01(\tR\x06peerIP\"\xed\x01\n" +
	"\x15TailscalePingResponse\x12\x1c\n" +
	"\tlatencyMs\x18\x01 \x01(\x01R\tlatencyMs\x12\x1a\n" +
	"\bisDirect\x18\x02 \x01(\bR\bisDirect\x12\x1a\n" +
	"\bendpoint\x18\x03 \x01(\tR\bendpoint\x12\"\n" +
	"\fderpRegionID\x18\x04 \x01(\x05R\fderpRegionID\x12&\n" +
	"\x0ederpRegionCode\x18\x05 \x01(\tR\x0ederpRegionCode\x12\x14\n" +
	"\x05error\x18\x06 \x01(\tR\x05error\x12\x1c\n" +
	"\tpeerRelay\x18\a \x01(\tR\tpeerRelay\"[\n" +
	"\x1bSetTailscaleExitNodeRequest\x12 \n" +
	"\vendpointTag\x18\x01 \x01(\tR\vendpointTag\x12\x1a\n" +
	"\bstableID\x18\x02 \x01(\tR\bstableID\":\n" +
	"\x16TailscaleLogoutRequest\x12 \n" +
	"\vendpointTag\x18\x01 \x01(\tR\vendpointTag\"B\n" +
	"\x1eTailscaleReauthenticateRequest\x12 \n" +
	"\vendpointTag\x18\x01 \x01(\tR\vendpointTag\"\x87\x01\n" +
	"\x1bTailscaleCertificateRequest\x12 \n" +
	"\vendpointTag\x18\x01 \x01(\tR\vendpointTag\x12\x16\n" +
	"\x06domain\x18\x02 \x01(\tR\x06domain\x12.\n" +
	"\x12minValiditySeconds\x18\x03 \x01(\x03R\x12minValiditySeconds\"d\n" +
	"\x14TailscaleCertificate\x12&\n" +
	"\x0ecertificatePEM\x18\x01 \x01(\fR\x0ecertificatePEM\x12$\n" +
	"\rprivateKeyPEM\x18\x02 \x01(\fR\rprivateKeyPEM\"\xc2\x01\n" +
	"\x19TailscaleSSHClientMessage\x121\n" +
	"\x05start\x18\x01 \x01(\v2\x19.daemon.TailscaleSSHStartH\x00R\x05start\x121\n" +
	"\x05input\x18\x02 \x01(\v2\x19.daemon.TailscaleSSHInputH\x00R\x05input\x124\n" +
	"\x06resize\x18\x03 \x01(\v2\x1a.daemon.TailscaleSSHResizeH\x00R\x06resizeB\t\n" +
	"\amessage\"\xcc\x02\n" +
	"\x11TailscaleSSHStart\x12 \n" +
	"\vendpointTag\x18\x01 \x01(\tR\vendpointTag\x12 \n" +
	"\vpeerAddress\x18\x02 \x01(\tR\vpeerAddress\x12\x1a\n" +
	"\busername\x18\x03 \x01(\tR\busername\x12\"\n" +
	"\fterminalType\x18\x04 \x01(\tR\fterminalType\x12\x18\n" +
	"\acolumns\x18\x05 \x01(\x05R\acolumns\x12\x12\n" +
	"\x04rows\x18\x06 \x01(\x05R\x04rows\x12 \n" +
	"\vwidthPixels\x18\a \x01(\x05R\vwidthPixels\x12\"\n" +
	"\fheightPixels\x18\b \x01(\x05R\fheightPixels\x12\x1a\n" +
	"\bhostKeys\x18\t \x03(\tR\bhostKeys\x12#\n" +
	"\rforward_agent\x18\n" +
	" \x01(\bR\fforwardAgent\"'\n" +
	"\x11TailscaleSSHInput\x12\x12\n" +
	"\x04data\x18\x01 \x01(\fR\x04data\"\x88\x01\n" +
	"\x12TailscaleSSHResize\x12\x18\n" +
	"\acolumns\x18\x01 \x01(\x05R\acolumns\x12\x12\n" +
	"\x04rows\x18\x02 \x01(\x05R\x04rows\x12 \n" +
	"\vwidthPixels\x18\x03 \x01(\x05R\vwidthPixels\x12\"\n" +
	"\fheightPixels\x18\x04 \x01(\x05R\fheightPixels\"\xb4\x02\n" +
	"\x19TailscaleSSHServerMessage\x12@\n" +
	"\n" +
	"authBanner\x18\x01 \x01(\v2\x1e.daemon.TailscaleSSHAuthBannerH\x00R\n" +
	"authBanner\x121\n" +
	"\x05ready\x18\x02 \x01(\v2\x19.daemon.TailscaleSSHReadyH\x00R\x05ready\x124\n" +
	"\x06output\x18\x03 \x01(\v2\x1a.daemon.TailscaleSSHOutputH\x00R\x06output\x12.\n" +
	"\x04exit\x18\x04 \x01(\v2\x18.daemon.TailscaleSSHExitH\x00R\x04exit\x121\n" +
	"\x05error\x18\x05 \x01(\v2\x19.daemon.TailscaleSSHErrorH\x00R\x05errorB\t\n" +
	"\amessage\"2\n" +
	"\x16TailscaleSSHAuthBanner\x12\x18\n" +
	"\amessage\x18\x01 \x01(\tR\amessage\"\x13\n" +
	"\x11TailscaleSSHReady\"(\n" +
	"\x12TailscaleSSHOutput\x12\x12\n" +
	"\x04data\x18\x01 \x01(\fR\x04data\"j\n" +
	"\x10TailscaleSSHExit\x12\x1a\n" +
	"\bexitCode\x18\x01 \x01(\x05R\bexitCode\x12\x16\n" +
	"\x06signal\x18\x02 \x01(\tR\x06signal\x12\"\n" +
	"\ferrorMessage\x18\x03 \x01(\tR\ferrorMessage\"-\n" +
	"\x11TailscaleSSHError\x12\x18\n" +
	"\amessage\x18\x01 \x01(\tR\amessage\"A\n" +
	"\x1dSubscribeTaildropInboxRequest\x12 \n" +
	"\vendpointTag\x18\x01 \x01(\tR\vendpointTag\"@\n" +
	"\x1cMarkTaildropInboxReadRequest\x12 \n" +
	"\vendpointTag\x18\x01 \x01(\tR\vendpointTag\"\x9a\x01\n" +
	"\rTaildropInbox\x12 \n" +
	"\vendpointTag\x18\x01 \x01(\tR\vendpointTag\x12*\n" +
	"\x05files\x18\x02 \x03(\v2\x14.daemon.TaildropFileR\x05files\x12;\n" +
	"\treceiving\x18\x03 \x03(\v2\x1d.daemon.TaildropReceivingFileR\treceiving\"\x92\x01\n" +
	"\fTaildropFile\x12\x12\n" +
	"\x04name\x18\x01 \x01(\tR\x04name\x12\x12\n" +
	"\x04size\x18\x02 \x01(\x03R\x04size\x12\x1e\n" +
	"\n" +
	"senderName\x18\x03 \x01(\tR\n" +
	"senderName\x12\x1e\n" +
	"\n" +
	"modifiedAt\x18\x04 \x01(\x03R\n" +
	"modifiedAt\x12\x1a\n" +
	"\bsenderID\x18\x05 \x01(\tR\bsenderID\"\xa1\x01\n" +
	"\x15TaildropReceivingFile\x12\x12\n" +
	"\x04name\x18\x01 \x01(\tR\x04name\x12\x12\n" +
	"\x04size\x18\x02 \x01(\x03R\x04size\x12$\n" +
	"\rreceivedBytes\x18\x03 \x01(\x03R\rreceivedBytes\x12\x1a\n" +
	"\bsenderID\x18\x04 \x01(\tR\bsenderID\x12\x1e\n" +
	"\n" +
	"senderName\x18\x05 \x01(\tR\n" +
	"senderName\"\xc4\x01\n" +
	"\x19TaildropSendClientMessage\x121\n" +
	"\x05start\x18\x01 \x01(\v2\x19.daemon.TaildropSendStartH\x00R\x05start\x121\n" +
	"\x05chunk\x18\x02 \x01(\v2\x19.daemon.TaildropFileChunkH\x00R\x05chunk\x126\n" +
	"\bfileDone\x18\x03 \x01(\v2\x18.daemon.TaildropFileDoneH\x00R\bfileDoneB\t\n" +
	"\amessage\"\x8d\x01\n" +
	"\x11TaildropSendStart\x12 \n" +
	"\vendpointTag\x18\x01 \x01(\tR\vendpointTag\x12\"\n" +
	"\fpeerStableID\x18\x02 \x01(\tR\fpeerStableID\x122\n" +
	"\x05files\x18\x03 \x03(\v2\x1c.daemon.TaildropOutgoingFileR\x05files\">\n" +
	"\x14TaildropOutgoingFile\x12\x12\n" +
	"\x04name\x18\x01 \x01(\tR\x04name\x12\x12\n" +
	"\x04size\x18\x02 \x01(\x03R\x04size\"'\n" +
	"\x11TaildropFileChunk\x12\x12\n" +
	"\x04data\x18\x01 \x01(\fR\x04data\"\x12\n" +
	"\x10TaildropFileDone\"\x8a\x01\n" +
	"\x19TaildropSendServerMessage\x12:\n" +
	"\bprogress\x18\x01 \x01(\v2\x1c.daemon.TaildropSendProgressH\x00R\bprogress\x12&\n" +
	"\rreceivedBytes\x18\x02 \x01(\x03H\x00R\rreceivedBytesB\t\n" +
	"\amessage\"x\n" +
	"\x14TaildropSendProgress\x12\x1c\n" +
	"\tfileIndex\x18\x01 \x01(\x05R\tfileIndex\x12\x1c\n" +
	"\tsentBytes\x18\x02 \x01(\x03R\tsentBytes\x12$\n" +
	"\rfileCompleted\x18\x03 \x01(\bR\rfileCompleted\"S\n" +
	"\x1bDownloadTaildropFileRequest\x12 \n" +
	"\vendpointTag\x18\x01 \x01(\tR\vendpointTag\x12\x12\n" +
	"\x04name\x18\x02 \x01(\tR\x04name\"C\n" +
	"\x19DownloadTaildropFileChunk\x12\x12\n" +
	"\x04size\x18\x01 \x01(\x03R\x04size\x12\x12\n" +
	"\x04data\x18\x02 \x01(\fR\x04data\"Q\n" +
	"\x19DeleteTaildropFileRequest\x12 \n" +
	"\vendpointTag\x18\x01 \x01(\tR\vendpointTag\x12\x12\n" +
	"\x04name\x18\x02 \x01(\tR\x04name\"r\n" +
	"\x1eCancelTaildropReceivingRequest\x12 \n" +
	"\vendpointTag\x18\x01 \x01(\tR\vendpointTag\x12\x1a\n" +
	"\bsenderID\x18\x02 \x01(\tR\bsenderID\x12\x12\n" +
	"\x04name\x18\x03 \x01(\tR\x04name\"\xc1\x01\n" +
	"\x12USBProviderMessage\x121\n" +
	"\x06attach\x18\x01 \x01(\v2\x17.daemon.USBDeviceAttachH\x00R\x06attach\x121\n" +
	"\x06detach\x18\x02 \x01(\v2\x17.daemon.USBDeviceDetachH\x00R\x06detach\x12:\n" +
	"\vurbResponse\x18\x03 \x01(\v2\x16.daemon.USBURBResponseH\x00R\vurbResponseB\t\n" +
	"\amessage\"\xe2\x01\n" +
	"\x10USBServerMessage\x12.\n" +
	"\x05ready\x18\x01 \x01(\v2\x16.daemon.USBDeviceReadyH\x00R\x05ready\x127\n" +
	"\n" +
	"urbRequest\x18\x02 \x01(\v2\x15.daemon.USBURBRequestH\x00R\n" +
	"urbRequest\x120\n" +
	"\x05abort\x18\x03 \x01(\v2\x18.daemon.USBEndpointAbortH\x00R\x05abort\x12(\n" +
	"\x05error\x18\x04 \x01(\v2\x10.daemon.USBErrorH\x00R\x05errorB\t\n" +
	"\amessage\"\x87\x04\n" +
	"\x13USBDeviceDescriptor\x12\x1a\n" +
	"\bdeviceId\x18\x01 \x01(\tR\bdeviceId\x12\x16\n" +
	"\x06busNum\x18\x02 \x01(\rR\x06busNum\x12\x16\n" +
	"\x06devNum\x18\x03 \x01(\rR\x06devNum\x12\x14\n" +
	"\x05speed\x18\x04 \x01(\rR\x05speed\x12\x1a\n" +
	"\bvendorId\x18\x05 \x01(\rR\bvendorId\x12\x1c\n" +
	"\tproductId\x18\x06 \x01(\rR\tproductId\x12\x1c\n" +
	"\tbcdDevice\x18\a \x01(\rR\tbcdDevice\x12 \n" +
	"\vdeviceClass\x18\b \x01(\rR\vdeviceClass\x12&\n" +
	"\x0edeviceSubClass\x18\t \x01(\rR\x0edeviceSubClass\x12&\n" +
	"\x0edeviceProtocol\x18\n" +
	" \x01(\rR\x0edeviceProtocol\x12.\n" +
	"\x12configurationValue\x18\v \x01(\rR\x12configurationValue\x12,\n" +
	"\x11numConfigurations\x18\f \x01(\rR\x11numConfigurations\x124\n" +
	"\n" +
	"interfaces\x18\r \x03(\v2\x14.daemon.USBInterfaceR\n" +
	"interfaces\x12\x16\n" +
	"\x06serial\x18\x0e \x01(\tR\x06serial\x12\x18\n" +
	"\aproduct\x18\x0f \x01(\tR\aproduct\"l\n" +
	"\x0fUSBDeviceAttach\x12\x1c\n" +
	"\tserverTag\x18\x01 \x01(\tR\tserverTag\x12;\n" +
	"\n" +
	"descriptor\x18\x02 \x01(\v2\x1b.daemon.USBDeviceDescriptorR\n" +
	"descriptor\"\x92\x01\n" +
	"\fUSBInterface\x12&\n" +
	"\x0einterfaceClass\x18\x01 \x01(\rR\x0einterfaceClass\x12,\n" +
	"\x11interfaceSubClass\x18\x02 \x01(\rR\x11interfaceSubClass\x12,\n" +
	"\x11interfaceProtocol\x18\x03 \x01(\rR\x11interfaceProtocol\"-\n" +
	"\x0fUSBDeviceDetach\x12\x1a\n" +
	"\bdeviceId\x18\x01 \x01(\tR\bdeviceId\"B\n" +
	"\x0eUSBDeviceReady\x12\x1a\n" +
	"\bdeviceId\x18\x01 \x01(\tR\bdeviceId\x12\x14\n" +
	"\x05busId\x18\x02 \x01(\tR\x05busId\"\xa1\x03\n" +
	"\rUSBURBRequest\x12\x1a\n" +
	"\bdeviceId\x18\x01 \x01(\tR\bdeviceId\x12\x10\n" +
	"\x03seq\x18\x02 \x01(\x04R\x03seq\x12\x1a\n" +
	"\bendpoint\x18\x03 \x01(\rR\bendpoint\x12 \n" +
	"\vdirectionIn\x18\x04 \x01(\bR\vdirectionIn\x12$\n" +
	"\rtransferFlags\x18\x05 \x01(\rR\rtransferFlags\x12\x14\n" +
	"\x05setup\x18\x06 \x01(\fR\x05setup\x122\n" +
	"\x14transferBufferLength\x18\a \x01(\rR\x14transferBufferLength\x12\x18\n" +
	"\aoutData\x18\b \x01(\fR\aoutData\x12(\n" +
	"\x0fnumberOfPackets\x18\t \x01(\x05R\x0fnumberOfPackets\x12\x1e\n" +
	"\n" +
	"startFrame\x18\n" +
	" \x01(\x05R\n" +
	"startFrame\x12\x1a\n" +
	"\binterval\x18\v \x01(\x05R\binterval\x124\n" +
	"\n" +
	"isoPackets\x18\f \x03(\v2\x14.daemon.USBIsoPacketR\n" +
	"isoPackets\"\xc8\x01\n" +
	"\x0eUSBURBResponse\x12\x1a\n" +
	"\bdeviceId\x18\x01 \x01(\tR\bdeviceId\x12\x10\n" +
	"\x03seq\x18\x02 \x01(\x04R\x03seq\x12\x16\n" +
	"\x06status\x18\x03 \x01(\x05R\x06status\x12\"\n" +
	"\factualLength\x18\x04 \x01(\x05R\factualLength\x12\x16\n" +
	"\x06inData\x18\x05 \x01(\fR\x06inData\x124\n" +
	"\n" +
	"isoPackets\x18\x06 \x03(\v2\x14.daemon.USBIsoPacketR\n" +
	"isoPackets\"z\n" +
	"\fUSBIsoPacket\x12\x16\n" +
	"\x06offset\x18\x01 \x01(\x05R\x06offset\x12\x16\n" +
	"\x06length\x18\x02 \x01(\x05R\x06length\x12\"\n" +
	"\factualLength\x18\x03 \x01(\x05R\factualLength\x12\x16\n" +
	"\x06status\x18\x04 \x01(\x05R\x06status\"J\n" +
	"\x10USBEndpointAbort\x12\x1a\n" +
	"\bdeviceId\x18\x01 \x01(\tR\bdeviceId\x12\x1a\n" +
	"\bendpoint\x18\x02 \x01(\rR\bendpoint\"@\n" +
	"\bUSBError\x12\x1a\n" +
	"\bdeviceId\x18\x01 \x01(\tR\bdeviceId\x12\x18\n" +
	"\amessage\x18\x02 \x01(\tR\amessage\"N\n" +
	"\x17USBIPServerStatusUpdate\x123\n" +
	"\aservers\x18\x01 \x03(\v2\x19.daemon.USBIPServerStatusR\aservers\"\x80\x01\n" +
	"\x11USBIPServerStatus\x12\x1c\n" +
	"\tserverTag\x18\x01 \x01(\tR\tserverTag\x121\n" +
	"\adevices\x18\x02 \x03(\v2\x17.daemon.USBSharedDeviceR\adevices\x12\x1a\n" +
	"\breadOnly\x18\x03 \x01(\bR\breadOnly\"\xdc\x01\n" +
	"\x0fUSBSharedDevice\x12;\n" +
	"\n" +
	"descriptor\x18\x01 \x01(\v2\x1b.daemon.USBDeviceDescriptorR\n" +
	"descriptor\x12\x14\n" +
	"\x05busId\x18\x02 \x01(\tR\x05busId\x12\x1a\n" +
	"\bstableId\x18\x03 \x01(\tR\bstableId\x12,\n" +
	"\abackend\x18\x04 \x01(\x0e2\x12.daemon.USBBackendR\abackend\x12,\n" +
	"\x05state\x18\x05 \x01(\x0e2\x16.daemon.USBDeviceStateR\x05state\"Z\n" +
	"\x17OpenConnectStatusUpdate\x12?\n" +
	"\tendpoints\x18\x01 \x03(\v2!.daemon.OpenConnectEndpointStatusR\tendpoints\"\x8e\x02\n" +
	"\x19OpenConnectEndpointStatus\x12 \n" +
	"\vendpointTag\x18\x01 \x01(\tR\vendpointTag\x12\x14\n" +
	"\x05state\x18\x02 \x01(\tR\x05state\x12\x1c\n" +
	"\tstateText\x18\x03 \x01(\tR\tstateText\x12F\n" +
	"\rauthChallenge\x18\x04 \x01(\v2 .daemon.OpenConnectAuthChallengeR\rauthChallenge\x12\x14\n" +
	"\x05error\x18\x05 \x01(\tR\x05error\x12=\n" +
	"\n" +
	"tunnelInfo\x18\x06 \x01(\v2\x1d.daemon.OpenConnectTunnelInfoR\n" +
	"tunnelInfo\"\xd9\x01\n" +
	"\x15OpenConnectTunnelInfo\x12\x16\n" +
	"\x06server\x18\x01 \x01(\tR\x06server\x12\x16\n" +
	"\x06flavor\x18\x02 \x01(\tR\x06flavor\x12\x1c\n" +
	"\ttransport\x18\x03 \x01(\tR\ttransport\x12\x12\n" +
	"\x04ipv4\x18\x04 \x03(\tR\x04ipv4\x12\x12\n" +
	"\x04ipv6\x18\x05 \x03(\tR\x04ipv6\x12\x10\n" +
	"\x03dns\x18\x06 \x03(\tR\x03dns\x12\x10\n" +
	"\x03mtu\x18\a \x01(\rR\x03mtu\x12&\n" +
	"\x0econnectedSince\x18\b \x01(\x03R\x0econnectedSince\"\xe9\x01\n" +
	"\x18OpenConnectAuthChallenge\x12\x0e\n" +
	"\x02id\x18\x01 \x01(\tR\x02id\x12\x16\n" +
	"\x06banner\x18\x02 \x01(\tR\x06banner\x12\x18\n" +
	"\amessage\x18\x03 \x01(\tR\amessage\x12\x14\n" +
	"\x05error\x18\x04 \x01(\tR\x05error\x12)\n" +
	"\x04form\x18\x05 \x01(\v2\x13.daemon.VPNAuthFormH\x00R\x04form\x12=\n" +
	"\abrowser\x18\x06 \x01(\v2!.daemon.OpenConnectBrowserRequestH\x00R\abrowserB\v\n" +
	"\tchallenge\"\x85\x02\n" +
	"\x19OpenConnectBrowserRequest\x12\x10\n" +
	"\x03url\x18\x01 \x01(\tR\x03url\x12\x1a\n" +
	"\bfinalURL\x18\x02 \x01(\tR\bfinalURL\x12 \n" +
	"\vcookieNames\x18\x03 \x03(\tR\vcookieNames\x12 \n" +
	"\vheaderNames\x18\x04 \x03(\tR\vheaderNames\x120\n" +
	"\x13callbackURLPrefixes\x18\x05 \x03(\tR\x13callbackURLPrefixes\x12*\n" +
	"\x10earlyCookieNames\x18\x06 \x03(\tR\x10earlyCookieNames\x12\x18\n" +
	"\acacheID\x18\a \x01(\tR\acacheID\"R\n" +
	"\x13OpenVPNStatusUpdate\x12;\n" +
	"\tendpoints\x18\x01 \x03(\v2\x1d.daemon.OpenVPNEndpointStatusR\tendpoints\"\xf6\x01\n" +
	"\x15OpenVPNEndpointStatus\x12 \n" +
	"\vendpointTag\x18\x01 \x01(\tR\vendpointTag\x12\x14\n" +
	"\x05state\x18\x02 \x01(\tR\x05state\x12\x1c\n" +
	"\tstateText\x18\x03 \x01(\tR\tstateText\x126\n" +
	"\tchallenge\x18\x04 \x01(\v2\x18.daemon.OpenVPNChallengeR\tchallenge\x12\x14\n" +
	"\x05error\x18\x05 \x01(\tR\x05error\x129\n" +
	"\n" +
	"tunnelInfo\x18\x06 \x01(\v2\x19.daemon.OpenVPNTunnelInfoR\n" +
	"tunnelInfo\"\xd7\x01\n" +
	"\x11OpenVPNTunnelInfo\x12\x16\n" +
	"\x06server\x18\x01 \x01(\tR\x06server\x12\x18\n" +
	"\anetwork\x18\x03 \x01(\tR\anetwork\x12\x12\n" +
	"\x04ipv4\x18\x04 \x03(\tR\x04ipv4\x12\x12\n" +
	"\x04ipv6\x18\x05 \x03(\tR\x04ipv6\x12\x10\n" +
	"\x03dns\x18\x06 \x03(\tR\x03dns\x12\x10\n" +
	"\x03mtu\x18\a \x01(\rR\x03mtu\x12&\n" +
	"\x0econnectedSince\x18\b \x01(\x03R\x0econnectedSince\x12\x16\n" +
	"\x06cipher\x18\t \x01(\tR\x06cipherJ\x04\b\x02\x10\x03\"\xfa\x01\n" +
	"\x10OpenVPNChallenge\x12\x0e\n" +
	"\x02id\x18\x01 \x01(\tR\x02id\x12\x12\n" +
	"\x04kind\x18\x02 \x01(\tR\x04kind\x12\x1a\n" +
	"\busername\x18\x03 \x01(\tR\busername\x12\x18\n" +
	"\amessage\x18\x04 \x01(\tR\amessage\x12\x10\n" +
	"\x03url\x18\x05 \x01(\tR\x03url\x12$\n" +
	"\rsecretMessage\x18\x06 \x01(\tR\rsecretMessage\x12\x12\n" +
	"\x04echo\x18\a \x01(\bR\x04echo\x12$\n" +
	"\rpreviousError\x18\b \x01(\tR\rpreviousError\x12\x1a\n" +
	"\bdeadline\x18\t \x01(\x03R\bdeadline\"\xb0\x01\n" +
	"\x1aOpenVPNChallengeSubmission\x12 \n" +
	"\vendpointTag\x18\x01 \x01(\tR\vendpointTag\x12 \n" +
	"\vchallengeID\x18\x02 \x01(\tR\vchallengeID\x12\x1a\n" +
	"\busername\x18\x03 \x01(\tR\busername\x12\x1a\n" +
	"\bpassword\x18\x04 \x01(\tR\bpassword\x12\x16\n" +
	"\x06secret\x18\x05 \x01(\tR\x06secret\"J\n" +
	"\x0fVPNStatusUpdate\x127\n" +
	"\tendpoints\x18\x01 \x03(\v2\x19.daemon.VPNEndpointStatusR\tendpoints\"\xdc\x02\n" +
	"\x11VPNEndpointStatus\x12 \n" +
	"\vendpointTag\x18\x01 \x01(\tR\vendpointTag\x12\"\n" +
	"\fendpointType\x18\x02 \x01(\tR\fendpointType\x12\"\n" +
	"\fprotocolName\x18\x03 \x01(\tR\fprotocolName\x12\x14\n" +
	"\x05state\x18\x04 \x01(\tR\x05state\x12\x1c\n" +
	"\tstateText\x18\x05 \x01(\tR\tstateText\x12\x14\n" +
	"\x05error\x18\x06 \x01(\tR\x05error\x12\x1c\n" +
	"\tlastError\x18\a \x01(\tR\tlastError\x125\n" +
	"\n" +
	"tunnelInfo\x18\b \x01(\v2\x15.daemon.VPNTunnelInfoR\n" +
	"tunnelInfo\x12>\n" +
	"\rauthChallenge\x18\t \x01(\v2\x18.daemon.VPNAuthChallengeR\rauthChallenge\"\xed\x02\n" +
	"\rVPNTunnelInfo\x12\x16\n" +
	"\x06server\x18\x01 \x01(\tR\x06server\x12\x1c\n" +
	"\ttransport\x18\x02 \x01(\tR\ttransport\x12\x18\n" +
	"\anetwork\x18\x03 \x01(\tR\anetwork\x12\x16\n" +
	"\x06flavor\x18\x04 \x01(\tR\x06flavor\x12\x16\n" +
	"\x06cipher\x18\x05 \x01(\tR\x06cipher\x12\x1e\n" +
	"\n" +
	"authMethod\x18\x06 \x01(\tR\n" +
	"authMethod\x12\"\n" +
	"\flocalAddress\x18\a \x01(\tR\flocalAddress\x12$\n" +
	"\rremoteAddress\x18\b \x01(\tR\rremoteAddress\x12\x12\n" +
	"\x04ipv4\x18\t \x03(\tR\x04ipv4\x12\x12\n" +
	"\x04ipv6\x18\n" +
	" \x03(\tR\x04ipv6\x12\x10\n" +
	"\x03dns\x18\v \x03(\tR\x03dns\x12\x10\n" +
	"\x03mtu\x18\f \x01(\rR\x03mtu\x12&\n" +
	"\x0econnectedSince\x18\r \x01(\x03R\x0econnectedSince\"\xe3\x02\n" +
	"\x10VPNAuthChallenge\x12\x0e\n" +
	"\x02id\x18\x01 \x01(\tR\x02id\x12\x16\n" +
	"\x06banner\x18\x02 \x01(\tR\x06banner\x12\x18\n" +
	"\amessage\x18\x03 \x01(\tR\amessage\x12\x14\n" +
	"\x05error\x18\x04 \x01(\tR\x05error\x12)\n" +
	"\x04form\x18\x05 \x01(\v2\x13.daemon.VPNAuthFormH\x00R\x04form\x125\n" +
	"\abrowser\x18\x06 \x01(\v2\x19.daemon.VPNBrowserRequestH\x00R\abrowser\x12,\n" +
	"\x05links\x18\r \x01(\v2\x14.daemon.VPNAuthLinksH\x00R\x05links\x12\x1c\n" +
	"\aopenURL\x18\a \x01(\tB\x02\x18\x01R\aopenURL\x12\x1a\n" +
	"\bdeadline\x18\b \x01(\x03R\bdeadline\x12\x1a\n" +
	"\busername\x18\t \x01(\tR\busernameB\v\n" +
	"\tchallengeJ\x04\b\n" +
	"\x10\r\"j\n" +
	"\fVPNAuthLinks\x12&\n" +
	"\x04urls\x18\x01 \x03(\v2\x12.daemon.VPNAuthURLR\x04urls\x122\n" +
	"\x14canRequestDeviceCode\x18\x02 \x01(\bR\x14canRequestDeviceCode\"d\n" +
	"\n" +
	"VPNAuthURL\x12\x10\n" +
	"\x03url\x18\x01 \x01(\tR\x03url\x12\x14\n" +
	"\x05local\x18\x02 \x01(\bR\x05local\x12\x12\n" +
	"\x04code\x18\x03 \x01(\tR\x04code\x12\x1a\n" +
	"\bdeadline\x18\x04 \x01(\x03R\bdeadline\"?\n" +
	"\vVPNAuthForm\x120\n" +
	"\x06fields\x18\x01 \x03(\v2\x18.daemon.VPNAuthFormFieldR\x06fields\"\xc1\x01\n" +
	"\x10VPNAuthFormField\x12$\n" +
	"\rsubmissionKey\x18\x01 \x01(\tR\rsubmissionKey\x12\x12\n" +
	"\x04name\x18\x02 \x01(\tR\x04name\x12\x14\n" +
	"\x05label\x18\x03 \x01(\tR\x05label\x12\x12\n" +
	"\x04kind\x18\x04 \x01(\tR\x04kind\x12\x14\n" +
	"\x05value\x18\x05 \x01(\tR\x05value\x123\n" +
	"\aoptions\x18\x06 \x03(\v2\x19.daemon.VPNAuthFormChoiceR\aoptions\"?\n" +
	"\x11VPNAuthFormChoice\x12\x14\n" +
	"\x05value\x18\x01 \x01(\tR\x05value\x12\x14\n" +
	"\x05label\x18\x02 \x01(\tR\x05label\"\xf3\x01\n" +
	"\x11VPNBrowserRequest\x12\x10\n" +
	"\x03url\x18\x01 \x01(\tR\x03url\x12\x1c\n" +
	"\tstorageID\x18\x02 \x01(\tR\tstorageID\x128\n" +
	"\bcallback\x18\x03 \x01(\v2\x1a.daemon.VPNBrowserCallbackH\x00R\bcallback\x125\n" +
	"\acookies\x18\x04 \x01(\v2\x19.daemon.VPNBrowserCookiesH\x00R\acookies\x125\n" +
	"\aheaders\x18\x05 \x01(\v2\x19.daemon.VPNBrowserHeadersH\x00R\aheadersB\x06\n" +
	"\x04mode\"0\n" +
	"\x12VPNBrowserCallback\x12\x1a\n" +
	"\bprefixes\x18\x01 \x03(\tR\bprefixes\"e\n" +
	"\x11VPNBrowserCookies\x12\x1a\n" +
	"\bfinalURL\x18\x01 \x01(\tR\bfinalURL\x12\x14\n" +
	"\x05names\x18\x02 \x03(\tR\x05names\x12\x1e\n" +
	"\n" +
	"earlyNames\x18\x03 \x03(\tR\n" +
	"earlyNames\"S\n" +
	"\x11VPNBrowserHeaders\x12\x1a\n" +
	"\brequired\x18\x01 \x03(\tR\brequired\x12\"\n" +
	"\falternatives\x18\x02 \x03(\tR\falternatives\"<\n" +
	"\x10VPNBrowserCookie\x12\x12\n" +
	"\x04name\x18\x01 \x01(\tR\x04name\x12\x14\n" +
	"\x05value\x18\x02 \x01(\tR\x05value\">\n" +
	"\x10VPNBrowserHeader\x12\x12\n" +
	"\x04name\x18\x01 \x01(\tR\x04name\x12\x16\n" +
	"\x06values\x18\x02 \x03(\tR\x06values\"\x91\x01\n" +
	"\x13VPNAuthFormResponse\x12?\n" +
	"\x06values\x18\x01 \x03(\v2'.daemon.VPNAuthFormResponse.ValuesEntryR\x06values\x1a9\n" +
	"\vValuesEntry\x12\x10\n" +
	"\x03key\x18\x01 \x01(\tR\x03key\x12\x14\n" +
	"\x05value\x18\x02 \x01(\tR\x05value:\x028\x01\"\x96\x01\n" +
	"\x10VPNBrowserResult\x12\x1a\n" +
	"\bfinalURL\x18\x01 \x01(\tR\bfinalURL\x122\n" +
	"\acookies\x18\x02 \x03(\v2\x18.daemon.VPNBrowserCookieR\acookies\x122\n" +
	"\aheaders\x18\x03 \x03(\v2\x18.daemon.VPNBrowserHeaderR\aheaders\"\xda\x01\n" +
	"\x19VPNAuthResponseSubmission\x12 \n" +
	"\vendpointTag\x18\x01 \x01(\tR\vendpointTag\x12 \n" +
	"\vchallengeID\x18\x02 \x01(\tR\vchallengeID\x121\n" +
	"\x04form\x18\x03 \x01(\v2\x1b.daemon.VPNAuthFormResponseH\x00R\x04form\x124\n" +
	"\abrowser\x18\x04 \x01(\v2\x18.daemon.VPNBrowserResultH\x00R\abrowserB\n" +
	"\n" +
	"\bresponseJ\x04\b\x05\x10\x06\"S\n" +
	"\rVPNAuthTarget\x12 \n" +
	"\vendpointTag\x18\x01 \x01(\tR\vendpointTag\x12 \n" +
	"\vchallengeID\x18\x02 \x01(\tR\vchallengeID\"~\n" +
	"\x11NotificationEvent\x12*\n" +
	"\x04send\x18\x01 \x01(\v2\x14.daemon.NotificationH\x00R\x04send\x124\n" +
	"\x06cancel\x18\x02 \x01(\v2\x1a.daemon.NotificationCancelH\x00R\x06cancelB\a\n" +
	"\x05event\"\xc2\x01\n" +
	"\fNotification\x12\x1e\n" +
	"\n" +
	"identifier\x18\x01 \x01(\tR\n" +
	"identifier\x12\x1a\n" +
	"\btypeName\x18\x02 \x01(\tR\btypeName\x12\x16\n" +
	"\x06typeID\x18\x03 \x01(\x05R\x06typeID\x12\x14\n" +
	"\x05title\x18\x04 \x01(\tR\x05title\x12\x1a\n" +
	"\bsubtitle\x18\x05 \x01(\tR\bsubtitle\x12\x12\n" +
	"\x04body\x18\x06 \x01(\tR\x04body\x12\x18\n" +
	"\aopenURL\x18\a \x01(\tR\aopenURL\"L\n" +
	"\x12NotificationCancel\x12\x1e\n" +
	"\n" +
	"identifier\x18\x01 \x01(\tR\n" +
	"identifier\x12\x16\n" +
	"\x06typeID\x18\x02 \x01(\x05R\x06typeID\"h\n" +
	"\x16URLTestOutboundRequest\x12 \n" +
	"\voutboundTag\x18\x01 \x01(\tR\voutboundTag\x12\x12\n" +
	"\x04link\x18\x02 \x01(\tR\x04link\x12\x18\n" +
	"\atimeout\x18\x03 \x01(\rR\atimeout\"E\n" +
	"\x17URLTestOutboundResponse\x12\x14\n" +
	"\x05delay\x18\x01 \x01(\rR\x05delay\x12\x14\n" +
	"\x05error\x18\x02 \x01(\tR\x05error\"8\n" +
	"\x0eHttpHeaderPair\x12\x10\n" +
	"\x03key\x18\x01 \x01(\tR\x03key\x12\x14\n" +
	"\x05value\x18\x02 \x01(\tR\x05value\"\xb8\x01\n" +
	"\x18GetURLViaOutboundRequest\x12 \n" +
	"\voutboundTag\x18\x01 \x01(\tR\voutboundTag\x12\x12\n" +
	"\x04link\x18\x02 \x01(\tR\x04link\x12\x18\n" +
	"\atimeout\x18\x03 \x01(\rR\atimeout\x12\x1a\n" +
	"\bmaxBytes\x18\x04 \x01(\rR\bmaxBytes\x120\n" +
	"\aheaders\x18\x05 \x03(\v2\x16.daemon.HttpHeaderPairR\aheaders\"\x87\x03\n" +
	"\x19GetURLViaOutboundResponse\x12\x1e\n" +
	"\n" +
	"httpStatus\x18\x01 \x01(\rR\n" +
	"httpStatus\x12\x12\n" +
	"\x04body\x18\x02 \x01(\fR\x04body\x12\x1c\n" +
	"\ttruncated\x18\x03 \x01(\bR\ttruncated\x12 \n" +
	"\vcontentType\x18\x04 \x01(\tR\vcontentType\x12\x1e\n" +
	"\n" +
	"remoteAddr\x18\x05 \x01(\tR\n" +
	"remoteAddr\x12\x1c\n" +
	"\telapsedMs\x18\x06 \x01(\rR\telapsedMs\x12\x14\n" +
	"\x05error\x18\a \x01(\tR\x05error\x12@\n" +
	"\x0fresponseHeaders\x18\b \x03(\v2\x16.daemon.HttpHeaderPairR\x0fresponseHeaders\x12*\n" +
	"\x10headersTruncated\x18\t \x01(\bR\x10headersTruncated\x124\n" +
	"\tredirects\x18\n" +
	" \x03(\v2\x16.daemon.GetURLRedirectR\tredirects\"\xc2\x01\n" +
	"\x0eGetURLRedirect\x12\x12\n" +
	"\x04link\x18\x01 \x01(\tR\x04link\x12\x1e\n" +
	"\n" +
	"httpStatus\x18\x02 \x01(\rR\n" +
	"httpStatus\x12\x1a\n" +
	"\blocation\x18\x03 \x01(\tR\blocation\x12\x1e\n" +
	"\n" +
	"remoteAddr\x18\x04 \x01(\tR\n" +
	"remoteAddr\x12@\n" +
	"\x0fresponseHeaders\x18\x05 \x03(\v2\x16.daemon.HttpHeaderPairR\x0fresponseHeaders\"\xdc\x01\n" +
	"\x14ConnectionTestSource\x12\x18\n" +
	"\ainbound\x18\x01 \x01(\tR\ainbound\x12 \n" +
	"\vpackageName\x18\x02 \x01(\tR\vpackageName\x12\x10\n" +
	"\x03uid\x18\x03 \x01(\x05R\x03uid\x12 \n" +
	"\vprocessPath\x18\x04 \x01(\tR\vprocessPath\x12\x1a\n" +
	"\bsourceIP\x18\x05 \x01(\tR\bsourceIP\x12\x1c\n" +
	"\tsourceMAC\x18\x06 \x01(\tR\tsourceMAC\x12\x1a\n" +
	"\bauthUser\x18\a \x01(\tR\bauthUser\"\x84\x03\n" +
	"\x15ConnectionTestRequest\x12\x12\n" +
	"\x04link\x18\x01 \x01(\tR\x04link\x12 \n" +
	"\voutboundTag\x18\x02 \x01(\tR\voutboundTag\x124\n" +
	"\x06source\x18\x03 \x01(\v2\x1c.daemon.ConnectionTestSourceR\x06source\x12\x16\n" +
	"\x06appDNS\x18\x04 \x01(\bR\x06appDNS\x12\x1c\n" +
	"\tconnectIP\x18\x05 \x01(\tR\tconnectIP\x12\x14\n" +
	"\x05fresh\x18\x06 \x01(\bR\x05fresh\x121\n" +
	"\x05depth\x18\a \x01(\x0e2\x1b.daemon.ConnectionTestDepthR\x05depth\x12\x18\n" +
	"\anetwork\x18\b \x01(\tR\anetwork\x12\x18\n" +
	"\atimeout\x18\t \x01(\rR\atimeout\x12\x1a\n" +
	"\bmaxBytes\x18\n" +
	" \x01(\rR\bmaxBytes\x120\n" +
	"\aheaders\x18\v \x03(\v2\x16.daemon.HttpHeaderPairR\aheaders\"<\n" +
	"\x12ConnectionTestAttr\x12\x10\n" +
	"\x03key\x18\x01 \x01(\tR\x03key\x12\x14\n" +
	"\x05value\x18\x02 \x01(\tR\x05value\"\xa8\x02\n" +
	"\x13ConnectionTestStage\x12\x0e\n" +
	"\x02id\x18\x01 \x01(\rR\x02id\x12\x16\n" +
	"\x06parent\x18\x02 \x01(\rR\x06parent\x12\x12\n" +
	"\x04kind\x18\x03 \x01(\tR\x04kind\x12\x18\n" +
	"\asubject\x18\x04 \x01(\tR\asubject\x12\x18\n" +
	"\astartMs\x18\x05 \x01(\rR\astartMs\x12\x1e\n" +
	"\n" +
	"durationMs\x18\x06 \x01(\rR\n" +
	"durationMs\x129\n" +
	"\x06result\x18\a \x01(\x0e2!.daemon.ConnectionTestStageResultR\x06result\x12\x14\n" +
	"\x05error\x18\b \x01(\tR\x05error\x120\n" +
	"\x05attrs\x18\t \x03(\v2\x1a.daemon.ConnectionTestAttrR\x05attrs\"\xaf\x01\n" +
	"\x15ConnectionTestFinding\x12\x12\n" +
	"\x04code\x18\x01 \x01(\tR\x04code\x128\n" +
	"\x05level\x18\x02 \x01(\x0e2\".daemon.ConnectionTestFindingLevelR\x05level\x12\x16\n" +
	"\x06stages\x18\x03 \x03(\rR\x06stages\x120\n" +
	"\x05attrs\x18\x04 \x03(\v2\x1a.daemon.ConnectionTestAttrR\x05attrs\"\xaf\x03\n" +
	"\x14ConnectionTestResult\x12\x14\n" +
	"\x05error\x18\x01 \x01(\tR\x05error\x12\x1c\n" +
	"\trootCause\x18\x02 \x01(\rR\trootCause\x129\n" +
	"\bfindings\x18\x03 \x03(\v2\x1d.daemon.ConnectionTestFindingR\bfindings\x12\x1e\n" +
	"\n" +
	"httpStatus\x18\x04 \x01(\rR\n" +
	"httpStatus\x12\x12\n" +
	"\x04body\x18\x05 \x01(\fR\x04body\x12\x1c\n" +
	"\ttruncated\x18\x06 \x01(\bR\ttruncated\x12 \n" +
	"\vcontentType\x18\a \x01(\tR\vcontentType\x12\x1c\n" +
	"\telapsedMs\x18\b \x01(\rR\telapsedMs\x12(\n" +
	"\x0fstagesTruncated\x18\t \x01(\bR\x0fstagesTruncated\x12@\n" +
	"\x0fresponseHeaders\x18\n" +
	" \x03(\v2\x16.daemon.HttpHeaderPairR\x0fresponseHeaders\x12*\n" +
	"\x10headersTruncated\x18\v \x01(\bR\x10headersTruncated\"\x8e\x01\n" +
	"\x16ConnectionTestProgress\x123\n" +
	"\x05stage\x18\x01 \x01(\v2\x1b.daemon.ConnectionTestStageH\x00R\x05stage\x126\n" +
	"\x06result\x18\x02 \x01(\v2\x1c.daemon.ConnectionTestResultH\x00R\x06resultB\a\n" +
	"\x05event\"\xcc\x01\n" +
	"\x04Rule\x12\x12\n" +
	"\x04type\x18\x01 \x01(\tR\x04type\x12\x18\n" +
	"\apayload\x18\x02 \x01(\tR\apayload\x12\x16\n" +
	"\x06action\x18\x03 \x01(\tR\x06action\x12\x14\n" +
	"\x05isDNS\x18\x04 \x01(\bR\x05isDNS\x12\x14\n" +
	"\x05index\x18\x05 \x01(\x05R\x05index\x12\x1e\n" +
	"\n" +
	"matchCount\x18\x06 \x01(\x04R\n" +
	"matchCount\x12\x16\n" +
	"\x06upload\x18\a \x01(\x03R\x06upload\x12\x1a\n" +
	"\bdownload\x18\b \x01(\x03R\bdownload\".\n" +
	"\bRuleList\x12\"\n" +
	"\x05rules\x18\x01 \x03(\v2\f.daemon.RuleR\x05rules\"D\n" +
	"\x1aSubscribeDNSQueriesRequest\x12&\n" +
	"\x0eincludeAnswers\x18\x01 \x01(\bR\x0eincludeAnswers\"\x84\x04\n" +
	"\rDnsQueryEvent\x12\x16\n" +
	"\x06domain\x18\x01 \x01(\tR\x06domain\x12\x1c\n" +
	"\tqueryType\x18\x02 \x01(\rR\tqueryType\x12\x14\n" +
	"\x05rcode\x18\x03 \x01(\x05R\x05rcode\x12\x10\n" +
	"\x03ttl\x18\x04 \x01(\rR\x03ttl\x12\x16\n" +
	"\x06source\x18\x05 \x01(\tR\x06source\x125\n" +
	"\vprocessInfo\x18\x06 \x01(\v2\x13.daemon.ProcessInfoR\vprocessInfo\x12\x16\n" +
	"\x06failed\x18\a \x01(\bR\x06failed\x12\x14\n" +
	"\x05error\x18\b \x01(\tR\x05error\x12+\n" +
	"\aanswers\x18\t \x03(\v2\x11.daemon.DnsAnswerR\aanswers\x12\x1c\n" +
	"\tdnsServer\x18\n" +
	" \x01(\tR\tdnsServer\x12$\n" +
	"\rdnsServerType\x18\v \x01(\tR\rdnsServerType\x12\x1a\n" +
	"\boutbound\x18\f \x03(\tR\boutbound\x12\"\n" +
	"\fdnsGroupPath\x18\r \x03(\tR\fdnsGroupPath\x123\n" +
	"\battempts\x18\x0e \x03(\v2\x17.daemon.DnsGroupAttemptR\battempts\x12\x16\n" +
	"\x06fanned\x18\x0f \x01(\bR\x06fanned\x12\x1a\n" +
	"\bsurvival\x18\x10 \x01(\bR\bsurvival\"y\n" +
	"\x0fDnsGroupAttempt\x12\x16\n" +
	"\x06server\x18\x01 \x01(\tR\x06server\x12\x1e\n" +
	"\n" +
	"serverType\x18\x02 \x01(\tR\n" +
	"serverType\x12\x18\n" +
	"\aoutcome\x18\x03 \x01(\tR\aoutcome\x12\x14\n" +
	"\x05rttMs\x18\x04 \x01(\rR\x05rttMs\"[\n" +
	"\tDnsAnswer\x12\x12\n" +
	"\x04name\x18\x01 \x01(\tR\x04name\x12\x12\n" +
	"\x04type\x18\x02 \x01(\rR\x04type\x12\x14\n" +
	"\x05rdata\x18\x03 \x01(\tR\x05rdata\x12\x10\n" +
	"\x03ttl\x18\x04 \x01(\rR\x03ttl\",\n" +
	"\x0eGetPoolRequest\x12\x1a\n" +
	"\bgroupTag\x18\x01 \x01(\tR\bgroupTag\"#\n" +
	"\x0fGetGroupRequest\x12\x10\n" +
	"\x03tag\x18\x01 \x01(\tR\x03tag\"\xb8\x01\n" +
	"\bPoolSlot\x12\x12\n" +
	"\x04slot\x18\x01 \x01(\rR\x04slot\x12\x10\n" +
	"\x03tag\x18\x02 \x01(\tR\x03tag\x12\x14\n" +
	"\x05delay\x18\x03 \x01(\rR\x05delay\x12 \n" +
	"\vquarantined\x18\x04 \x01(\bR\vquarantined\x12 \n" +
	"\vconnections\x18\x05 \x01(\rR\vconnections\x12,\n" +
	"\x11confirmedFailures\x18\x06 \x01(\rR\x11confirmedFailures\"\xb2\x01\n" +
	"\bPoolList\x12&\n" +
	"\x05slots\x18\x01 \x03(\v2\x10.daemon.PoolSlotR\x05slots\x12 \n" +
	"\vshiftedKeys\x18\x02 \x01(\rR\vshiftedKeys\x12\x1e\n" +
	"\n" +
	"markedKeys\x18\x03 \x01(\rR\n" +
	"markedKeys\x12\x16\n" +
	"\x06frozen\x18\x04 \x01(\bR\x06frozen\x12$\n" +
	"\rfrozenSeconds\x18\x05 \x01(\rR\rfrozenSeconds\"\xf4\x01\n" +
	"\x0eDnsGroupMember\x12\x10\n" +
	"\x03tag\x18\x01 \x01(\tR\x03tag\x12\x1e\n" +
	"\n" +
	"serverType\x18\x02 \x01(\tR\n" +
	"serverType\x12\x14\n" +
	"\x05clean\x18\x03 \x01(\bR\x05clean\x12\x1e\n" +
	"\n" +
	"liveErrors\x18\x04 \x01(\rR\n" +
	"liveErrors\x12&\n" +
	"\x0elastErrorAgeMs\x18\x05 \x01(\x03R\x0elastErrorAgeMs\x12\x1a\n" +
	"\bliveWins\x18\x06 \x01(\rR\bliveWins\x12\x18\n" +
	"\acurrent\x18\a \x01(\bR\acurrent\x12\x1c\n" +
	"\tlastRttMs\x18\b \x01(\rR\tlastRttMs\"\x81\x01\n" +
	"\rDnsGroupState\x12\x10\n" +
	"\x03tag\x18\x01 \x01(\tR\x03tag\x12\x12\n" +
	"\x04mode\x18\x02 \x01(\tR\x04mode\x12\x18\n" +
	"\acurrent\x18\x03 \x01(\tR\acurrent\x120\n" +
	"\amembers\x18\x06 \x03(\v2\x16.daemon.DnsGroupMemberR\amembers\"=\n" +
	"\fDnsGroupList\x12-\n" +
	"\x06groups\x18\x01 \x03(\v2\x15.daemon.DnsGroupStateR\x06groups\")\n" +
	"\rRunningConfig\x12\x18\n" +
	"\acontent\x18\x01 \x01(\tR\acontent\",\n" +
	"\x18GetOutboundConfigRequest\x12\x10\n" +
	"\x03tag\x18\x01 \x01(\tR\x03tag\"*\n" +
	"\x0eOutboundConfig\x12\x18\n" +
	"\acontent\x18\x01 \x01(\tR\acontent\")\n" +
	"\x15GetChainStatusRequest\x12\x10\n" +
	"\x03tag\x18\x01 \x01(\tR\x03tag\"\xa9\x01\n" +
	"\rChainPosition\x12\x10\n" +
	"\x03tag\x18\x01 \x01(\tR\x03tag\x12\x18\n" +
	"\aisGroup\x18\x02 \x01(\bR\aisGroup\x12\x10\n" +
	"\x03now\x18\x03 \x01(\tR\x03now\x12 \n" +
	"\vtransparent\x18\x04 \x01(\bR\vtransparent\x12\x16\n" +
	"\x06errors\x18\x05 \x01(\x03R\x06errors\x12\x1a\n" +
	"\bdisabled\x18\a \x01(\bR\bdisabledJ\x04\b\x06\x10\a\"\x93\x01\n" +
	"\n" +
	"ChainState\x12\x10\n" +
	"\x03tag\x18\x01 \x01(\tR\x03tag\x123\n" +
	"\tpositions\x18\x02 \x03(\v2\x15.daemon.ChainPositionR\tpositions\x12\x14\n" +
	"\x05dials\x18\x03 \x01(\x03R\x05dials\x12\x16\n" +
	"\x06errors\x18\x04 \x01(\x03R\x06errorsJ\x04\b\x05\x10\x06J\x04\b\x06\x10\aJ\x04\b\a\x10\b\"r\n" +
	"\x1eSetChainPositionEnabledRequest\x12\x1a\n" +
	"\bchainTag\x18\x01 \x01(\tR\bchainTag\x12\x1a\n" +
	"\bposition\x18\x02 \x01(\x05R\bposition\x12\x18\n" +
	"\aenabled\x18\x03 \x01(\bR\aenabled\"'\n" +
	"\x1fSetChainPositionEnabledResponseJ\x04\b\x01\x10\x02\"G\n" +
	"\x19SetEndpointEnabledRequest\x12\x10\n" +
	"\x03tag\x18\x01 \x01(\tR\x03tag\x12\x18\n" +
	"\aenabled\x18\x02 \x01(\bR\aenabled\"2\n" +
	"\x1aSetEndpointEnabledResponse\x12\x14\n" +
	"\x05state\x18\x01 \x01(\tR\x05state\"S\n" +
	"\x15TailscaleLoginRequest\x12 \n" +
	"\vendpointTag\x18\x01 \x01(\tR\vendpointTag\x12\x18\n" +
	"\aauthKey\x18\x02 \x01(\tR\aauthKey\"\xf8\x01\n" +
	"\n" +
	"PeerStatus\x12\x1c\n" +
	"\tpublicKey\x18\x01 \x01(\tR\tpublicKey\x12\x1a\n" +
	"\bendpoint\x18\x02 \x01(\tR\bendpoint\x12,\n" +
	"\x11lastHandshakeUnix\x18\x03 \x01(\x03R\x11lastHandshakeUnix\x12\x18\n" +
	"\arxBytes\x18\x04 \x01(\x03R\arxBytes\x12\x18\n" +
	"\atxBytes\x18\x05 \x01(\x03R\atxBytes\x12&\n" +
	"\x0esessionRxBytes\x18\x06 \x01(\x03R\x0esessionRxBytes\x12&\n" +
	"\x0esessionTxBytes\x18\a \x01(\x03R\x0esessionTxBytes\"*\n" +
	"\x16WireGuardStatusRequest\x12\x10\n" +
	"\x03tag\x18\x01 \x01(\tR\x03tag\"\xb7\x01\n" +
	"\x17WireGuardEndpointStatus\x12 \n" +
	"\vendpointTag\x18\x01 \x01(\tR\vendpointTag\x12$\n" +
	"\rendpointState\x18\x02 \x01(\tR\rendpointState\x12*\n" +
	"\x10idleSinceSeconds\x18\x03 \x01(\x03R\x10idleSinceSeconds\x12(\n" +
	"\x05peers\x18\x04 \x03(\v2\x12.daemon.PeerStatusR\x05peers\"'\n" +
	"\x13MasqueStatusRequest\x12\x10\n" +
	"\x03tag\x18\x01 \x01(\tR\x03tag\"\xd8\x04\n" +
	"\x14MasqueEndpointStatus\x12 \n" +
	"\vendpointTag\x18\x01 \x01(\tR\vendpointTag\x12\x14\n" +
	"\x05state\x18\x02 \x01(\tR\x05state\x12\x1c\n" +
	"\ttransport\x18\x03 \x01(\tR\ttransport\x12.\n" +
	"\x12connectedSinceUnix\x18\x04 \x01(\x03R\x12connectedSinceUnix\x12\x1c\n" +
	"\tlastError\x18\x05 \x01(\tR\tlastError\x12$\n" +
	"\rlastErrorUnix\x18\x06 \x01(\x03R\rlastErrorUnix\x12\x1e\n" +
	"\n" +
	"http3Error\x18\a \x01(\tR\n" +
	"http3Error\x12&\n" +
	"\x0ehttp3ErrorUnix\x18\b \x01(\x03R\x0ehttp3ErrorUnix\x12(\n" +
	"\x0fhandshakeDetour\x18\t \x01(\tR\x0fhandshakeDetour\x12.\n" +
	"\x12handshakeDetourUDP\x18\n" +
	" \x01(\tR\x12handshakeDetourUDP\x124\n" +
	"\x15handshakeDetourTunnel\x18\v \x01(\tR\x15handshakeDetourTunnel\x122\n" +
	"\x14handshakeDetourMoved\x18\f \x01(\bR\x14handshakeDetourMoved\x126\n" +
	"\x16handshakeDetourFailure\x18\r \x01(\tR\x16handshakeDetourFailure\x122\n" +
	"\x14handshakeDetourStage\x18\x0e \x01(\tR\x14handshakeDetourStage\":\n" +
	"\x16TailscaleStatusRequest\x12 \n" +
	"\vendpointTag\x18\x01 \x01(\tR\vendpointTag\"J\n" +
	"\x10SetImpairRequest\x12 \n" +
	"\voutboundTag\x18\x01 \x01(\tR\voutboundTag\x12\x14\n" +
	"\x05entry\x18\x02 \x01(\tR\x05entry\"\x81\x01\n" +
	"\x15ScheduleImpairRequest\x12 \n" +
	"\voutboundTag\x18\x01 \x01(\tR\voutboundTag\x12\x18\n" +
	"\aentries\x18\x02 \x01(\tR\aentries\x12\x14\n" +
	"\x05start\x18\x03 \x01(\tR\x05start\x12\x16\n" +
	"\x06repeat\x18\x04 \x01(\tR\x06repeat\"7\n" +
	"\x13ImpairStatusRequest\x12 \n" +
	"\voutboundTag\x18\x01 \x01(\tR\voutboundTag\"\"\n" +
	"\fImpairStatus\x12\x12\n" +
	"\x04json\x18\x01 \x01(\tR\x04json\"\xaf\x01\n" +
	"\x11ConnectionRefusal\x12\x1c\n" +
	"\truleIndex\x18\x01 \x01(\rR\truleIndex\x12\x16\n" +
	"\x06method\x18\x02 \x01(\tR\x06method\x12\x14\n" +
	"\x05count\x18\x03 \x01(\x03R\x05count\x12\x18\n" +
	"\afirstAt\x18\x04 \x01(\x03R\afirstAt\x12\x16\n" +
	"\x06lastAt\x18\x05 \x01(\x03R\x06lastAt\x12\x1c\n" +
	"\tqueryType\x18\x06 \x01(\rR\tqueryType\"\xcf\x02\n" +
	"\x11MatchRouteRequest\x12\x16\n" +
	"\x06target\x18\x01 \x01(\tR\x06target\x12\x18\n" +
	"\anetwork\x18\x02 \x01(\tR\anetwork\x12\x12\n" +
	"\x04port\x18\x03 \x01(\rR\x04port\x124\n" +
	"\x06source\x18\x04 \x01(\v2\x1c.daemon.ConnectionTestSourceR\x06source\x12\x16\n" +
	"\x06appDNS\x18\x05 \x01(\bR\x06appDNS\x12\x16\n" +
	"\x06domain\x18\x06 \x01(\tR\x06domain\x12\x1a\n" +
	"\bprotocol\x18\a \x01(\tR\bprotocol\x12\x16\n" +
	"\x06client\x18\b \x01(\tR\x06client\x12\x1e\n" +
	"\n" +
	"sourcePort\x18\t \x01(\rR\n" +
	"sourcePort\x12&\n" +
	"\x0esourceHostname\x18\n" +
	" \x01(\tR\x0esourceHostname\x12\x12\n" +
	"\x04user\x18\v \x01(\tR\x04user\"b\n" +
	"\x16MatchRouteNotEvaluated\x12\x1c\n" +
	"\truleIndex\x18\x01 \x01(\x05R\truleIndex\x12\x12\n" +
	"\x04rule\x18\x02 \x01(\tR\x04rule\x12\x16\n" +
	"\x06reason\x18\x03 \x01(\tR\x06reason\"\x92\x03\n" +
	"\x12MatchRouteResponse\x12\x14\n" +
	"\x05error\x18\x01 \x01(\tR\x05error\x12\x1c\n" +
	"\truleIndex\x18\x02 \x01(\x05R\truleIndex\x12\x12\n" +
	"\x04rule\x18\x03 \x01(\tR\x04rule\x12\x16\n" +
	"\x06action\x18\x04 \x01(\tR\x06action\x12\x1a\n" +
	"\boutbound\x18\x05 \x01(\tR\boutbound\x12\x14\n" +
	"\x05chain\x18\x06 \x03(\tR\x05chain\x12\x18\n" +
	"\aruleSet\x18\a \x01(\tR\aruleSet\x12\x1a\n" +
	"\bruleSets\x18\b \x03(\tR\bruleSets\x12\x1c\n" +
	"\taddresses\x18\t \x03(\tR\taddresses\x12\x1c\n" +
	"\tdnsServer\x18\n" +
	" \x01(\tR\tdnsServer\x12\x18\n" +
	"\adnsRule\x18\v \x01(\tR\adnsRule\x12\x1a\n" +
	"\bdnsError\x18\f \x01(\tR\bdnsError\x12B\n" +
	"\fnotEvaluated\x18\r \x03(\v2\x1e.daemon.MatchRouteNotEvaluatedR\fnotEvaluated\"8\n" +
	"\x14NetBirdStatusRequest\x12 \n" +
	"\vendpointTag\x18\x01 \x01(\tR\vendpointTag\"\xe3\x02\n" +
	"\x15NetBirdEndpointStatus\x121\n" +
	"\x06status\x18\x01 \x01(\v2\x19.daemon.VPNEndpointStatusR\x06status\x12'\n" +
	"\x04self\x18\x02 \x01(\v2\x13.daemon.NetBirdPeerR\x04self\x12)\n" +
	"\x05peers\x18\x03 \x03(\v2\x13.daemon.NetBirdPeerR\x05peers\x129\n" +
	"\bexitNode\x18\x04 \x01(\v2\x1d.daemon.NetBirdExitNodeStatusR\bexitNode\x124\n" +
	"\texitNodes\x18\x05 \x03(\v2\x16.daemon.NetBirdNetworkR\texitNodes\x122\n" +
	"\bnetworks\x18\x06 \x03(\v2\x16.daemon.NetBirdNetworkR\bnetworks\x12\x1e\n" +
	"\n" +
	"registered\x18\a \x01(\bR\n" +
	"registered\"\xa9\x03\n" +
	"\vNetBirdPeer\x12\x1c\n" +
	"\tpublicKey\x18\x01 \x01(\tR\tpublicKey\x12\x1a\n" +
	"\bhostName\x18\x02 \x01(\tR\bhostName\x12\x12\n" +
	"\x04fqdn\x18\x03 \x01(\tR\x04fqdn\x12\"\n" +
	"\fagentVersion\x18\x04 \x01(\tR\fagentVersion\x12\x1e\n" +
	"\n" +
	"netBirdIPs\x18\x05 \x03(\tR\n" +
	"netBirdIPs\x12\x1e\n" +
	"\n" +
	"connection\x18\x06 \x01(\tR\n" +
	"connection\x12\x18\n" +
	"\arelayed\x18\a \x01(\bR\arelayed\x12\x1a\n" +
	"\bendpoint\x18\b \x01(\tR\bendpoint\x12 \n" +
	"\vrelayServer\x18\t \x01(\tR\vrelayServer\x12\x18\n" +
	"\aexpired\x18\n" +
	" \x01(\bR\aexpired\x12\x1a\n" +
	"\bexitNode\x18\v \x01(\bR\bexitNode\x12&\n" +
	"\x0eexitNodeOption\x18\f \x01(\bR\x0eexitNodeOption\x12\x18\n" +
	"\arxBytes\x18\r \x01(\x03R\arxBytes\x12\x18\n" +
	"\atxBytes\x18\x0e \x01(\x03R\atxBytes\"j\n" +
	"\x18NetBirdExitNodeSelection\x12\x12\n" +
	"\x04mode\x18\x01 \x01(\tR\x04mode\x12\x1c\n" +
	"\tnetworkID\x18\x02 \x01(\tR\tnetworkID\x12\x1c\n" +
	"\tpublicKey\x18\x03 \x01(\tR\tpublicKey\"\xfd\x01\n" +
	"\x15NetBirdExitNodeStatus\x12>\n" +
	"\tselection\x18\x01 \x01(\v2 .daemon.NetBirdExitNodeSelectionR\tselection\x12(\n" +
	"\x0fdefaultExitNode\x18\x02 \x01(\tR\x0fdefaultExitNode\x121\n" +
	"\x04ipv4\x18\x03 \x01(\v2\x1d.daemon.NetBirdActiveExitNodeR\x04ipv4\x121\n" +
	"\x04ipv6\x18\x04 \x01(\v2\x1d.daemon.NetBirdActiveExitNodeR\x04ipv6\x12\x14\n" +
	"\x05error\x18\x05 \x01(\tR\x05error\"S\n" +
	"\x15NetBirdActiveExitNode\x12\x1c\n" +
	"\tnetworkID\x18\x01 \x01(\tR\tnetworkID\x12\x1c\n" +
	"\tpublicKey\x18\x02 \x01(\tR\tpublicKey\"o\n" +
	"\x0eNetBirdNetwork\x12\x0e\n" +
	"\x02id\x18\x01 \x01(\tR\x02id\x12\x18\n" +
	"\aenabled\x18\x02 \x01(\bR\aenabled\x123\n" +
	"\x06routes\x18\x03 \x03(\v2\x1b.daemon.NetBirdNetworkRouteR\x06routes\"\x9b\x01\n" +
	"\x13NetBirdNetworkRoute\x12\x16\n" +
	"\x06prefix\x18\x01 \x01(\tR\x06prefix\x12\x18\n" +
	"\adomains\x18\x02 \x03(\tR\adomains\x12\x1c\n" +
	"\taddresses\x18\x03 \x03(\tR\taddresses\x12\x14\n" +
	"\x05peers\x18\x04 \x03(\tR\x05peers\x12\x1e\n" +
	"\n" +
	"activePeer\x18\x05 \x01(\tR\n" +
	"activePeer\"T\n" +
	"\x12NetBirdPingRequest\x12 \n" +
	"\vendpointTag\x18\x01 \x01(\tR\vendpointTag\x12\x1c\n" +
	"\tpublicKey\x18\x02 \x01(\tR\tpublicKey\"\xa3\x01\n" +
	"\x13NetBirdPingResponse\x12\x1c\n" +
	"\tlatencyMs\x18\x01 \x01(\x01R\tlatencyMs\x12\x1a\n" +
	"\bisDirect\x18\x02 \x01(\bR\bisDirect\x12\x1a\n" +
	"\bendpoint\x18\x03 \x01(\tR\bendpoint\x12 \n" +
	"\vrelayServer\x18\x04 \x01(\tR\vrelayServer\x12\x14\n" +
	"\x05error\x18\x05 \x01(\tR\x05error\"}\n" +
	"\x19SetNetBirdExitNodeRequest\x12 \n" +
	"\vendpointTag\x18\x01 \x01(\tR\vendpointTag\x12>\n" +
	"\tselection\x18\x02 \x01(\v2 .daemon.NetBirdExitNodeSelectionR\tselection\"w\n" +
	"\x19SetNetBirdNetworksRequest\x12 \n" +
	"\vendpointTag\x18\x01 \x01(\tR\vendpointTag\x12\x1e\n" +
	"\n" +
	"networkIDs\x18\x02 \x03(\tR\n" +
	"networkIDs\x12\x18\n" +
	"\aenabled\x18\x03 \x01(\bR\aenabled\"7\n" +
	"\x13NetBirdLoginRequest\x12 \n" +
	"\vendpointTag\x18\x01 \x01(\tR\vendpointTag\"8\n" +
	"\x14NetBirdLogoutRequest\x12 \n" +
	"\vendpointTag\x18\x01 \x01(\tR\vendpointTag*U\n" +
	"\bLogLevel\x12\t\n" +
	"\x05PANIC\x10\x00\x12\t\n" +
	"\x05FATAL\x10\x01\x12\t\n" +
	"\x05ERROR\x10\x02\x12\b\n" +
	"\x04WARN\x10\x03\x12\b\n" +
	"\x04INFO\x10\x04\x12\t\n" +
	"\x05DEBUG\x10\x05\x12\t\n" +
	"\x05TRACE\x10\x06*\xad\x01\n" +
	"\x13ConnectionEventType\x12\x18\n" +
	"\x14CONNECTION_EVENT_NEW\x10\x00\x12\x1b\n" +
	"\x17CONNECTION_EVENT_UPDATE\x10\x01\x12\x1b\n" +
	"\x17CONNECTION_EVENT_CLOSED\x10\x02\x12\x1c\n" +
	"\x18CONNECTION_EVENT_REFUSED\x10d\x12$\n" +
	" CONNECTION_EVENT_REFUSED_REMOVED\x10e*l\n" +
	"\x0eUSBDeviceState\x12\x19\n" +
	"\x15USB_DEVICE_STATE_IDLE\x10\x00\x12\x1d\n" +
	"\x19USB_DEVICE_STATE_ATTACHED\x10\x01\x12 \n" +
	"\x1cUSB_DEVICE_STATE_UNAVAILABLE\x10\x02*\x9e\x01\n" +
	"\n" +
	"USBBackend\x12\x1b\n" +
	"\x17USB_BACKEND_UNSPECIFIED\x10\x00\x12\x1b\n" +
	"\x17USB_BACKEND_LINUX_SYSFS\x10\x01\x12\x17\n" +
	"\x13USB_BACKEND_DYNAMIC\x10\x02\x12\x1c\n" +
	"\x18USB_BACKEND_DARWIN_IOKIT\x10\x03\x12\x1f\n" +
	"\x1bUSB_BACKEND_WINDOWS_VBOXUSB\x10\x04*X\n" +
	"\x13ConnectionTestDepth\x12\x0e\n" +
	"\n" +
	"DEPTH_HTTP\x10\x00\x12\r\n" +
	"\tDEPTH_DNS\x10\x01\x12\x0f\n" +
	"\vDEPTH_ROUTE\x10\x02\x12\x11\n" +
	"\rDEPTH_CONNECT\x10\x03*\x9e\x01\n" +
	"\x19ConnectionTestStageResult\x12\x11\n" +
	"\rSTAGE_RUNNING\x10\x00\x12\f\n" +
	"\bSTAGE_OK\x10\x01\x12\x10\n" +
	"\fSTAGE_FAILED\x10\x02\x12\x11\n" +
	"\rSTAGE_SKIPPED\x10\x03\x12\x10\n" +
	"\fSTAGE_REUSED\x10\x04\x12\x10\n" +
	"\fSTAGE_NO_ACK\x10\x05\x12\x17\n" +
	"\x13STAGE_NOT_EVALUATED\x10\x06*X\n" +
	"\x1aConnectionTestFindingLevel\x12\x10\n" +
	"\fFINDING_INFO\x10\x00\x12\x13\n" +
	"\x0fFINDING_WARNING\x10\x01\x12\x13\n" +
	"\x0fFINDING_PROBLEM\x10\x02*\x93\x01\n" +
	"\x11TailscalePeerPath\x12\x1c\n" +
	"\x18TAILSCALE_PEER_PATH_NONE\x10\x00\x12\x1e\n" +
	"\x1aTAILSCALE_PEER_PATH_DIRECT\x10\x01\x12\"\n" +
	"\x1eTAILSCALE_PEER_PATH_PEER_RELAY\x10\x02\x12\x1c\n" +
	"\x18TAILSCALE_PEER_PATH_DERP\x10\x032\x830\n" +
	"\x0eStartedService\x127\n" +
	"\n" +
	"GetVersion\x12\x16.google.protobuf.Empty\x1a\x0f.daemon.Version\"\x00\x12K\n" +
	"\x16SubscribeServiceStatus\x12\x16.google.protobuf.Empty\x1a\x15.daemon.ServiceStatus\"\x000\x01\x127\n" +
	"\fSubscribeLog\x12\x16.google.protobuf.Empty\x1a\v.daemon.Log\"\x000\x01\x12G\n" +
	"\x12GetDefaultLogLevel\x12\x16.google.protobuf.Empty\x1a\x17.daemon.DefaultLogLevel\"\x00\x12=\n" +
	"\tClearLogs\x12\x16.google.protobuf.Empty\x1a\x16.google.protobuf.Empty\"\x00\x12E\n" +
	"\x0fSubscribeStatus\x12\x1e.daemon.SubscribeStatusRequest\x1a\x0e.daemon.Status\"\x000\x01\x12=\n" +
	"\x0fSubscribeGroups\x12\x16.google.protobuf.Empty\x1a\x0e.daemon.Groups\"\x000\x01\x12G\n" +
	"\x12GetClashModeStatus\x12\x16.google.protobuf.Empty\x1a\x17.daemon.ClashModeStatus\"\x00\x12C\n" +
	"\x12SubscribeClashMode\x12\x16.google.protobuf.Empty\x1a\x11.daemon.ClashMode\"\x000\x01\x12;\n" +
	"\fSetClashMode\x12\x11.daemon.ClashMode\x1a\x16.google.protobuf.Empty\"\x00\x12;\n" +
	"\aURLTest\x12\x16.daemon.URLTestRequest\x1a\x16.google.protobuf.Empty\"\x00\x12I\n" +
	"\x0eSelectOutbound\x12\x1d.daemon.SelectOutboundRequest\x1a\x16.google.protobuf.Empty\"\x00\x12I\n" +
	"\x0eSetGroupExpand\x12\x1d.daemon.SetGroupExpandRequest\x1a\x16.google.protobuf.Empty\"\x00\x12Y\n" +
	"\x14SubscribeConnections\x12#.daemon.SubscribeConnectionsRequest\x1a\x18.daemon.ConnectionEvents\"\x000\x01\x12K\n" +
	"\x0fCloseConnection\x12\x1e.daemon.CloseConnectionRequest\x1a\x16.google.protobuf.Empty\"\x00\x12G\n" +
	"\x13CloseAllConnections\x12\x16.google.protobuf.Empty\x1a\x16.google.protobuf.Empty\"\x00\x12M\n" +
	"\x15GetDeprecatedWarnings\x12\x16.google.protobuf.Empty\x1a\x1a.daemon.DeprecatedWarnings\"\x00\x12;\n" +
	"\fGetStartedAt\x12\x16.google.protobuf.Empty\x1a\x11.daemon.StartedAt\"\x00\x12F\n" +
	"\x12SubscribeOutbounds\x12\x16.google.protobuf.Empty\x1a\x14.daemon.OutboundList\"\x000\x01\x12d\n" +
	"\x17StartNetworkQualityTest\x12!.daemon.NetworkQualityTestRequest\x1a\".daemon.NetworkQualityTestProgress\"\x000\x01\x12F\n" +
	"\rStartSTUNTest\x12\x17.daemon.STUNTestRequest\x1a\x18.daemon.STUNTestProgress\"\x000\x01\x12U\n" +
	"\x18SubscribeTailscaleStatus\x12\x16.google.protobuf.Empty\x1a\x1d.daemon.TailscaleStatusUpdate\"\x000\x01\x12U\n" +
	"\x12StartTailscalePing\x12\x1c.daemon.TailscalePingRequest\x1a\x1d.daemon.TailscalePingResponse\"\x000\x01\x12U\n" +
	"\x14SetTailscaleExitNode\x12#.daemon.SetTailscaleExitNodeRequest\x1a\x16.google.protobuf.Empty\"\x00\x12K\n" +
	"\x0fTailscaleLogout\x12\x1e.daemon.TailscaleLogoutRequest\x1a\x16.google.protobuf.Empty\"\x00\x12[\n" +
	"\x17TailscaleReauthenticate\x12&.daemon.TailscaleReauthenticateRequest\x1a\x16.google.protobuf.Empty\"\x00\x12^\n" +
	"\x17GetTailscaleCertificate\x12#.daemon.TailscaleCertificateRequest\x1a\x1c.daemon.TailscaleCertificate\"\x00\x12f\n" +
	"\x18StartTailscaleSSHSession\x12!.daemon.TailscaleSSHClientMessage\x1a!.daemon.TailscaleSSHServerMessage\"\x00(\x010\x01\x12Y\n" +
	"\x16SubscribeNetBirdStatus\x12\x1c.daemon.NetBirdStatusRequest\x1a\x1d.daemon.NetBirdEndpointStatus\"\x000\x01\x12O\n" +
	"\x10StartNetBirdPing\x12\x1a.daemon.NetBirdPingRequest\x1a\x1b.daemon.NetBirdPingResponse\"\x000\x01\x12Q\n" +
	"\x12SetNetBirdExitNode\x12!.daemon.SetNetBirdExitNodeRequest\x1a\x16.google.protobuf.Empty\"\x00\x12Q\n" +
	"\x12SetNetBirdNetworks\x12!.daemon.SetNetBirdNetworksRequest\x1a\x16.google.protobuf.Empty\"\x00\x12E\n" +
	"\fNetBirdLogin\x12\x1b.daemon.NetBirdLoginRequest\x1a\x16.google.protobuf.Empty\"\x00\x12G\n" +
	"\rNetBirdLogout\x12\x1c.daemon.NetBirdLogoutRequest\x1a\x16.google.protobuf.Empty\"\x00\x12Z\n" +
	"\x16SubscribeTaildropInbox\x12%.daemon.SubscribeTaildropInboxRequest\x1a\x15.daemon.TaildropInbox\"\x000\x01\x12W\n" +
	"\x15MarkTaildropInboxRead\x12$.daemon.MarkTaildropInboxReadRequest\x1a\x16.google.protobuf.Empty\"\x00\x12_\n" +
	"\x11SendTaildropFiles\x12!.daemon.TaildropSendClientMessage\x1a!.daemon.TaildropSendServerMessage\"\x00(\x010\x01\x12b\n" +
	"\x14DownloadTaildropFile\x12#.daemon.DownloadTaildropFileRequest\x1a!.daemon.DownloadTaildropFileChunk\"\x000\x01\x12Q\n" +
	"\x12DeleteTaildropFile\x12!.daemon.DeleteTaildropFileRequest\x1a\x16.google.protobuf.Empty\"\x00\x12[\n" +
	"\x17CancelTaildropReceiving\x12&.daemon.CancelTaildropReceivingRequest\x1a\x16.google.protobuf.Empty\"\x00\x12O\n" +
	"\x11ProvideUSBDevices\x12\x1a.daemon.USBProviderMessage\x1a\x18.daemon.USBServerMessage\"\x00(\x010\x01\x12Y\n" +
	"\x1aSubscribeUSBIPServerStatus\x12\x16.google.protobuf.Empty\x1a\x1f.daemon.USBIPServerStatusUpdate\"\x000\x01\x12Y\n" +
	"\x1aSubscribeOpenConnectStatus\x12\x16.google.protobuf.Empty\x1a\x1f.daemon.OpenConnectStatusUpdate\"\x000\x01\x12\\\n" +
	"\x1dSubmitOpenConnectAuthResponse\x12!.daemon.VPNAuthResponseSubmission\x1a\x16.google.protobuf.Empty\"\x00\x12Q\n" +
	"\x1eCancelOpenConnectAuthChallenge\x12\x15.daemon.VPNAuthTarget\x1a\x16.google.protobuf.Empty\"\x00\x12Q\n" +
	"\x16SubscribeOpenVPNStatus\x12\x16.google.protobuf.Empty\x1a\x1b.daemon.OpenVPNStatusUpdate\"\x000\x01\x12^\n" +
	"\x1eSubmitOpenVPNChallengeResponse\x12\".daemon.OpenVPNChallengeSubmission\x1a\x16.google.protobuf.Empty\"\x00\x12I\n" +
	"\x16CancelOpenVPNChallenge\x12\x15.daemon.VPNAuthTarget\x1a\x16.google.protobuf.Empty\"\x00\x12I\n" +
	"\x12SubscribeVPNStatus\x12\x16.google.protobuf.Empty\x1a\x17.daemon.VPNStatusUpdate\"\x000\x01\x12T\n" +
	"\x15SubmitVPNAuthResponse\x12!.daemon.VPNAuthResponseSubmission\x1a\x16.google.protobuf.Empty\"\x00\x12G\n" +
	"\x14RequestVPNDeviceCode\x12\x15.daemon.VPNAuthTarget\x1a\x16.google.protobuf.Empty\"\x00\x12I\n" +
	"\x16CancelVPNAuthChallenge\x12\x15.daemon.VPNAuthTarget\x1a\x16.google.protobuf.Empty\"\x00\x12O\n" +
	"\x16SubscribeNotifications\x12\x16.google.protobuf.Empty\x1a\x19.daemon.NotificationEvent\"\x000\x01\x12T\n" +
	"\x0fURLTestOutbound\x12\x1e.daemon.URLTestOutboundRequest\x1a\x1f.daemon.URLTestOutboundResponse\"\x00\x126\n" +
	"\bGetRules\x12\x16.google.protobuf.Empty\x1a\x10.daemon.RuleList\"\x00\x125\n" +
	"\tGetGroups\x12\x16.google.protobuf.Empty\x1a\x0e.daemon.Groups\"\x00\x124\n" +
	"\bGetGroup\x12\x17.daemon.GetGroupRequest\x1a\r.daemon.Group\"\x00\x12>\n" +
	"\fGetOutbounds\x12\x16.google.protobuf.Empty\x1a\x14.daemon.OutboundList\"\x00\x12T\n" +
	"\x13SubscribeDNSQueries\x12\".daemon.SubscribeDNSQueriesRequest\x1a\x15.daemon.DnsQueryEvent\"\x000\x01\x125\n" +
	"\aGetPool\x12\x16.daemon.GetPoolRequest\x1a\x10.daemon.PoolList\"\x00\x12>\n" +
	"\fGetDNSGroups\x12\x16.google.protobuf.Empty\x1a\x14.daemon.DnsGroupList\"\x00\x12C\n" +
	"\x10GetRunningConfig\x12\x16.google.protobuf.Empty\x1a\x15.daemon.RunningConfig\"\x00\x12Z\n" +
	"\x11GetURLViaOutbound\x12 .daemon.GetURLViaOutboundRequest\x1a!.daemon.GetURLViaOutboundResponse\"\x00\x12E\n" +
	"\x12GetEffectiveConfig\x12\x16.google.protobuf.Empty\x1a\x15.daemon.RunningConfig\"\x00\x12O\n" +
	"\x11GetOutboundConfig\x12 .daemon.GetOutboundConfigRequest\x1a\x16.daemon.OutboundConfig\"\x00\x12E\n" +
	"\x0eGetChainStatus\x12\x1d.daemon.GetChainStatusRequest\x1a\x12.daemon.ChainState\"\x00\x12l\n" +
	"\x17SetChainPositionEnabled\x12&.daemon.SetChainPositionEnabledRequest\x1a'.daemon.SetChainPositionEnabledResponse\"\x00\x12]\n" +
	"\x12SetEndpointEnabled\x12!.daemon.SetEndpointEnabledRequest\x1a\".daemon.SetEndpointEnabledResponse\"\x00\x12W\n" +
	"\x12GetWireGuardStatus\x12\x1e.daemon.WireGuardStatusRequest\x1a\x1f.daemon.WireGuardEndpointStatus\"\x00\x12W\n" +
	"\x12GetTailscaleStatus\x12\x1e.daemon.TailscaleStatusRequest\x1a\x1f.daemon.TailscaleEndpointStatus\"\x00\x12I\n" +
	"\x0eTailscaleLogin\x12\x1d.daemon.TailscaleLoginRequest\x1a\x16.google.protobuf.Empty\"\x00\x12X\n" +
	"\x13StartConnectionTest\x12\x1d.daemon.ConnectionTestRequest\x1a\x1e.daemon.ConnectionTestProgress\"\x000\x01\x12=\n" +
	"\tSetImpair\x12\x18.daemon.SetImpairRequest\x1a\x14.daemon.ImpairStatus\"\x00\x12G\n" +
	"\x0eScheduleImpair\x12\x1d.daemon.ScheduleImpairRequest\x1a\x14.daemon.ImpairStatus\"\x00\x12F\n" +
	"\x0fGetImpairStatus\x12\x1b.daemon.ImpairStatusRequest\x1a\x14.daemon.ImpairStatus\"\x00\x12A\n" +
	"\rClearDNSCache\x12\x16.google.protobuf.Empty\x1a\x16.google.protobuf.Empty\"\x00\x12N\n" +
	"\x0fGetMasqueStatus\x12\x1b.daemon.MasqueStatusRequest\x1a\x1c.daemon.MasqueEndpointStatus\"\x00\x12E\n" +
	"\n" +
	"MatchRoute\x12\x19.daemon.MatchRouteRequest\x1a\x1a.daemon.MatchRouteResponse\"\x00B%Z#github.com/sagernet/sing-box/daemonb\x06proto3"

var (
	file_daemon_started_service_proto_rawDescOnce sync.Once
	file_daemon_started_service_proto_rawDescData []byte
)

func file_daemon_started_service_proto_rawDescGZIP() []byte {
	file_daemon_started_service_proto_rawDescOnce.Do(func() {
		file_daemon_started_service_proto_rawDescData = protoimpl.X.CompressGZIP(unsafe.Slice(unsafe.StringData(file_daemon_started_service_proto_rawDesc), len(file_daemon_started_service_proto_rawDesc)))
	})
	return file_daemon_started_service_proto_rawDescData
}

var (
	file_daemon_started_service_proto_enumTypes = make([]protoimpl.EnumInfo, 9)
	file_daemon_started_service_proto_msgTypes  = make([]protoimpl.MessageInfo, 179)
	file_daemon_started_service_proto_goTypes   = []any{
		LogLevel(0),                             // 0: daemon.LogLevel
		ConnectionEventType(0),                  // 1: daemon.ConnectionEventType
		USBDeviceState(0),                       // 2: daemon.USBDeviceState
		USBBackend(0),                           // 3: daemon.USBBackend
		ConnectionTestDepth(0),                  // 4: daemon.ConnectionTestDepth
		ConnectionTestStageResult(0),            // 5: daemon.ConnectionTestStageResult
		ConnectionTestFindingLevel(0),           // 6: daemon.ConnectionTestFindingLevel
		TailscalePeerPath(0),                    // 7: daemon.TailscalePeerPath
		ServiceStatus_Type(0),                   // 8: daemon.ServiceStatus.Type
		(*Version)(nil),                         // 9: daemon.Version
		(*ServiceStatus)(nil),                   // 10: daemon.ServiceStatus
		(*SubscribeStatusRequest)(nil),          // 11: daemon.SubscribeStatusRequest
		(*Log)(nil),                             // 12: daemon.Log
		(*DefaultLogLevel)(nil),                 // 13: daemon.DefaultLogLevel
		(*Status)(nil),                          // 14: daemon.Status
		(*Groups)(nil),                          // 15: daemon.Groups
		(*Group)(nil),                           // 16: daemon.Group
		(*GroupItem)(nil),                       // 17: daemon.GroupItem
		(*URLTestRequest)(nil),                  // 18: daemon.URLTestRequest
		(*SelectOutboundRequest)(nil),           // 19: daemon.SelectOutboundRequest
		(*SetGroupExpandRequest)(nil),           // 20: daemon.SetGroupExpandRequest
		(*ClashMode)(nil),                       // 21: daemon.ClashMode
		(*ClashModeStatus)(nil),                 // 22: daemon.ClashModeStatus
		(*SubscribeConnectionsRequest)(nil),     // 23: daemon.SubscribeConnectionsRequest
		(*ConnectionEvent)(nil),                 // 24: daemon.ConnectionEvent
		(*ConnectionEvents)(nil),                // 25: daemon.ConnectionEvents
		(*Connection)(nil),                      // 26: daemon.Connection
		(*ProcessInfo)(nil),                     // 27: daemon.ProcessInfo
		(*CloseConnectionRequest)(nil),          // 28: daemon.CloseConnectionRequest
		(*DeprecatedWarnings)(nil),              // 29: daemon.DeprecatedWarnings
		(*DeprecatedWarning)(nil),               // 30: daemon.DeprecatedWarning
		(*StartedAt)(nil),                       // 31: daemon.StartedAt
		(*OutboundList)(nil),                    // 32: daemon.OutboundList
		(*NetworkQualityTestRequest)(nil),       // 33: daemon.NetworkQualityTestRequest
		(*NetworkQualityTestProgress)(nil),      // 34: daemon.NetworkQualityTestProgress
		(*STUNTestRequest)(nil),                 // 35: daemon.STUNTestRequest
		(*STUNTestProgress)(nil),                // 36: daemon.STUNTestProgress
		(*TailscaleStatusUpdate)(nil),           // 37: daemon.TailscaleStatusUpdate
		(*TailscaleEndpointStatus)(nil),         // 38: daemon.TailscaleEndpointStatus
		(*TailscaleUserGroup)(nil),              // 39: daemon.TailscaleUserGroup
		(*TailscalePeer)(nil),                   // 40: daemon.TailscalePeer
		(*TailscalePingRequest)(nil),            // 41: daemon.TailscalePingRequest
		(*TailscalePingResponse)(nil),           // 42: daemon.TailscalePingResponse
		(*SetTailscaleExitNodeRequest)(nil),     // 43: daemon.SetTailscaleExitNodeRequest
		(*TailscaleLogoutRequest)(nil),          // 44: daemon.TailscaleLogoutRequest
		(*TailscaleReauthenticateRequest)(nil),  // 45: daemon.TailscaleReauthenticateRequest
		(*TailscaleCertificateRequest)(nil),     // 46: daemon.TailscaleCertificateRequest
		(*TailscaleCertificate)(nil),            // 47: daemon.TailscaleCertificate
		(*TailscaleSSHClientMessage)(nil),       // 48: daemon.TailscaleSSHClientMessage
		(*TailscaleSSHStart)(nil),               // 49: daemon.TailscaleSSHStart
		(*TailscaleSSHInput)(nil),               // 50: daemon.TailscaleSSHInput
		(*TailscaleSSHResize)(nil),              // 51: daemon.TailscaleSSHResize
		(*TailscaleSSHServerMessage)(nil),       // 52: daemon.TailscaleSSHServerMessage
		(*TailscaleSSHAuthBanner)(nil),          // 53: daemon.TailscaleSSHAuthBanner
		(*TailscaleSSHReady)(nil),               // 54: daemon.TailscaleSSHReady
		(*TailscaleSSHOutput)(nil),              // 55: daemon.TailscaleSSHOutput
		(*TailscaleSSHExit)(nil),                // 56: daemon.TailscaleSSHExit
		(*TailscaleSSHError)(nil),               // 57: daemon.TailscaleSSHError
		(*SubscribeTaildropInboxRequest)(nil),   // 58: daemon.SubscribeTaildropInboxRequest
		(*MarkTaildropInboxReadRequest)(nil),    // 59: daemon.MarkTaildropInboxReadRequest
		(*TaildropInbox)(nil),                   // 60: daemon.TaildropInbox
		(*TaildropFile)(nil),                    // 61: daemon.TaildropFile
		(*TaildropReceivingFile)(nil),           // 62: daemon.TaildropReceivingFile
		(*TaildropSendClientMessage)(nil),       // 63: daemon.TaildropSendClientMessage
		(*TaildropSendStart)(nil),               // 64: daemon.TaildropSendStart
		(*TaildropOutgoingFile)(nil),            // 65: daemon.TaildropOutgoingFile
		(*TaildropFileChunk)(nil),               // 66: daemon.TaildropFileChunk
		(*TaildropFileDone)(nil),                // 67: daemon.TaildropFileDone
		(*TaildropSendServerMessage)(nil),       // 68: daemon.TaildropSendServerMessage
		(*TaildropSendProgress)(nil),            // 69: daemon.TaildropSendProgress
		(*DownloadTaildropFileRequest)(nil),     // 70: daemon.DownloadTaildropFileRequest
		(*DownloadTaildropFileChunk)(nil),       // 71: daemon.DownloadTaildropFileChunk
		(*DeleteTaildropFileRequest)(nil),       // 72: daemon.DeleteTaildropFileRequest
		(*CancelTaildropReceivingRequest)(nil),  // 73: daemon.CancelTaildropReceivingRequest
		(*USBProviderMessage)(nil),              // 74: daemon.USBProviderMessage
		(*USBServerMessage)(nil),                // 75: daemon.USBServerMessage
		(*USBDeviceDescriptor)(nil),             // 76: daemon.USBDeviceDescriptor
		(*USBDeviceAttach)(nil),                 // 77: daemon.USBDeviceAttach
		(*USBInterface)(nil),                    // 78: daemon.USBInterface
		(*USBDeviceDetach)(nil),                 // 79: daemon.USBDeviceDetach
		(*USBDeviceReady)(nil),                  // 80: daemon.USBDeviceReady
		(*USBURBRequest)(nil),                   // 81: daemon.USBURBRequest
		(*USBURBResponse)(nil),                  // 82: daemon.USBURBResponse
		(*USBIsoPacket)(nil),                    // 83: daemon.USBIsoPacket
		(*USBEndpointAbort)(nil),                // 84: daemon.USBEndpointAbort
		(*USBError)(nil),                        // 85: daemon.USBError
		(*USBIPServerStatusUpdate)(nil),         // 86: daemon.USBIPServerStatusUpdate
		(*USBIPServerStatus)(nil),               // 87: daemon.USBIPServerStatus
		(*USBSharedDevice)(nil),                 // 88: daemon.USBSharedDevice
		(*OpenConnectStatusUpdate)(nil),         // 89: daemon.OpenConnectStatusUpdate
		(*OpenConnectEndpointStatus)(nil),       // 90: daemon.OpenConnectEndpointStatus
		(*OpenConnectTunnelInfo)(nil),           // 91: daemon.OpenConnectTunnelInfo
		(*OpenConnectAuthChallenge)(nil),        // 92: daemon.OpenConnectAuthChallenge
		(*OpenConnectBrowserRequest)(nil),       // 93: daemon.OpenConnectBrowserRequest
		(*OpenVPNStatusUpdate)(nil),             // 94: daemon.OpenVPNStatusUpdate
		(*OpenVPNEndpointStatus)(nil),           // 95: daemon.OpenVPNEndpointStatus
		(*OpenVPNTunnelInfo)(nil),               // 96: daemon.OpenVPNTunnelInfo
		(*OpenVPNChallenge)(nil),                // 97: daemon.OpenVPNChallenge
		(*OpenVPNChallengeSubmission)(nil),      // 98: daemon.OpenVPNChallengeSubmission
		(*VPNStatusUpdate)(nil),                 // 99: daemon.VPNStatusUpdate
		(*VPNEndpointStatus)(nil),               // 100: daemon.VPNEndpointStatus
		(*VPNTunnelInfo)(nil),                   // 101: daemon.VPNTunnelInfo
		(*VPNAuthChallenge)(nil),                // 102: daemon.VPNAuthChallenge
		(*VPNAuthLinks)(nil),                    // 103: daemon.VPNAuthLinks
		(*VPNAuthURL)(nil),                      // 104: daemon.VPNAuthURL
		(*VPNAuthForm)(nil),                     // 105: daemon.VPNAuthForm
		(*VPNAuthFormField)(nil),                // 106: daemon.VPNAuthFormField
		(*VPNAuthFormChoice)(nil),               // 107: daemon.VPNAuthFormChoice
		(*VPNBrowserRequest)(nil),               // 108: daemon.VPNBrowserRequest
		(*VPNBrowserCallback)(nil),              // 109: daemon.VPNBrowserCallback
		(*VPNBrowserCookies)(nil),               // 110: daemon.VPNBrowserCookies
		(*VPNBrowserHeaders)(nil),               // 111: daemon.VPNBrowserHeaders
		(*VPNBrowserCookie)(nil),                // 112: daemon.VPNBrowserCookie
		(*VPNBrowserHeader)(nil),                // 113: daemon.VPNBrowserHeader
		(*VPNAuthFormResponse)(nil),             // 114: daemon.VPNAuthFormResponse
		(*VPNBrowserResult)(nil),                // 115: daemon.VPNBrowserResult
		(*VPNAuthResponseSubmission)(nil),       // 116: daemon.VPNAuthResponseSubmission
		(*VPNAuthTarget)(nil),                   // 117: daemon.VPNAuthTarget
		(*NotificationEvent)(nil),               // 118: daemon.NotificationEvent
		(*Notification)(nil),                    // 119: daemon.Notification
		(*NotificationCancel)(nil),              // 120: daemon.NotificationCancel
		(*URLTestOutboundRequest)(nil),          // 121: daemon.URLTestOutboundRequest
		(*URLTestOutboundResponse)(nil),         // 122: daemon.URLTestOutboundResponse
		(*HttpHeaderPair)(nil),                  // 123: daemon.HttpHeaderPair
		(*GetURLViaOutboundRequest)(nil),        // 124: daemon.GetURLViaOutboundRequest
		(*GetURLViaOutboundResponse)(nil),       // 125: daemon.GetURLViaOutboundResponse
		(*GetURLRedirect)(nil),                  // 126: daemon.GetURLRedirect
		(*ConnectionTestSource)(nil),            // 127: daemon.ConnectionTestSource
		(*ConnectionTestRequest)(nil),           // 128: daemon.ConnectionTestRequest
		(*ConnectionTestAttr)(nil),              // 129: daemon.ConnectionTestAttr
		(*ConnectionTestStage)(nil),             // 130: daemon.ConnectionTestStage
		(*ConnectionTestFinding)(nil),           // 131: daemon.ConnectionTestFinding
		(*ConnectionTestResult)(nil),            // 132: daemon.ConnectionTestResult
		(*ConnectionTestProgress)(nil),          // 133: daemon.ConnectionTestProgress
		(*Rule)(nil),                            // 134: daemon.Rule
		(*RuleList)(nil),                        // 135: daemon.RuleList
		(*SubscribeDNSQueriesRequest)(nil),      // 136: daemon.SubscribeDNSQueriesRequest
		(*DnsQueryEvent)(nil),                   // 137: daemon.DnsQueryEvent
		(*DnsGroupAttempt)(nil),                 // 138: daemon.DnsGroupAttempt
		(*DnsAnswer)(nil),                       // 139: daemon.DnsAnswer
		(*GetPoolRequest)(nil),                  // 140: daemon.GetPoolRequest
		(*GetGroupRequest)(nil),                 // 141: daemon.GetGroupRequest
		(*PoolSlot)(nil),                        // 142: daemon.PoolSlot
		(*PoolList)(nil),                        // 143: daemon.PoolList
		(*DnsGroupMember)(nil),                  // 144: daemon.DnsGroupMember
		(*DnsGroupState)(nil),                   // 145: daemon.DnsGroupState
		(*DnsGroupList)(nil),                    // 146: daemon.DnsGroupList
		(*RunningConfig)(nil),                   // 147: daemon.RunningConfig
		(*GetOutboundConfigRequest)(nil),        // 148: daemon.GetOutboundConfigRequest
		(*OutboundConfig)(nil),                  // 149: daemon.OutboundConfig
		(*GetChainStatusRequest)(nil),           // 150: daemon.GetChainStatusRequest
		(*ChainPosition)(nil),                   // 151: daemon.ChainPosition
		(*ChainState)(nil),                      // 152: daemon.ChainState
		(*SetChainPositionEnabledRequest)(nil),  // 153: daemon.SetChainPositionEnabledRequest
		(*SetChainPositionEnabledResponse)(nil), // 154: daemon.SetChainPositionEnabledResponse
		(*SetEndpointEnabledRequest)(nil),       // 155: daemon.SetEndpointEnabledRequest
		(*SetEndpointEnabledResponse)(nil),      // 156: daemon.SetEndpointEnabledResponse
		(*TailscaleLoginRequest)(nil),           // 157: daemon.TailscaleLoginRequest
		(*PeerStatus)(nil),                      // 158: daemon.PeerStatus
		(*WireGuardStatusRequest)(nil),          // 159: daemon.WireGuardStatusRequest
		(*WireGuardEndpointStatus)(nil),         // 160: daemon.WireGuardEndpointStatus
		(*MasqueStatusRequest)(nil),             // 161: daemon.MasqueStatusRequest
		(*MasqueEndpointStatus)(nil),            // 162: daemon.MasqueEndpointStatus
		(*TailscaleStatusRequest)(nil),          // 163: daemon.TailscaleStatusRequest
		(*SetImpairRequest)(nil),                // 164: daemon.SetImpairRequest
		(*ScheduleImpairRequest)(nil),           // 165: daemon.ScheduleImpairRequest
		(*ImpairStatusRequest)(nil),             // 166: daemon.ImpairStatusRequest
		(*ImpairStatus)(nil),                    // 167: daemon.ImpairStatus
		(*ConnectionRefusal)(nil),               // 168: daemon.ConnectionRefusal
		(*MatchRouteRequest)(nil),               // 169: daemon.MatchRouteRequest
		(*MatchRouteNotEvaluated)(nil),          // 170: daemon.MatchRouteNotEvaluated
		(*MatchRouteResponse)(nil),              // 171: daemon.MatchRouteResponse
		(*NetBirdStatusRequest)(nil),            // 172: daemon.NetBirdStatusRequest
		(*NetBirdEndpointStatus)(nil),           // 173: daemon.NetBirdEndpointStatus
		(*NetBirdPeer)(nil),                     // 174: daemon.NetBirdPeer
		(*NetBirdExitNodeSelection)(nil),        // 175: daemon.NetBirdExitNodeSelection
		(*NetBirdExitNodeStatus)(nil),           // 176: daemon.NetBirdExitNodeStatus
		(*NetBirdActiveExitNode)(nil),           // 177: daemon.NetBirdActiveExitNode
		(*NetBirdNetwork)(nil),                  // 178: daemon.NetBirdNetwork
		(*NetBirdNetworkRoute)(nil),             // 179: daemon.NetBirdNetworkRoute
		(*NetBirdPingRequest)(nil),              // 180: daemon.NetBirdPingRequest
		(*NetBirdPingResponse)(nil),             // 181: daemon.NetBirdPingResponse
		(*SetNetBirdExitNodeRequest)(nil),       // 182: daemon.SetNetBirdExitNodeRequest
		(*SetNetBirdNetworksRequest)(nil),       // 183: daemon.SetNetBirdNetworksRequest
		(*NetBirdLoginRequest)(nil),             // 184: daemon.NetBirdLoginRequest
		(*NetBirdLogoutRequest)(nil),            // 185: daemon.NetBirdLogoutRequest
		(*Log_Message)(nil),                     // 186: daemon.Log.Message
		nil,                                     // 187: daemon.VPNAuthFormResponse.ValuesEntry
		(*emptypb.Empty)(nil),                   // 188: google.protobuf.Empty
	}
)

var file_daemon_started_service_proto_depIdxs = []int32{
	8,   // 0: daemon.ServiceStatus.status:type_name -> daemon.ServiceStatus.Type
	186, // 1: daemon.Log.messages:type_name -> daemon.Log.Message
	0,   // 2: daemon.Log.defaultLevel:type_name -> daemon.LogLevel
	0,   // 3: daemon.DefaultLogLevel.level:type_name -> daemon.LogLevel
	16,  // 4: daemon.Groups.group:type_name -> daemon.Group
	17,  // 5: daemon.Group.items:type_name -> daemon.GroupItem
	1,   // 6: daemon.ConnectionEvent.type:type_name -> daemon.ConnectionEventType
	26,  // 7: daemon.ConnectionEvent.connection:type_name -> daemon.Connection
	24,  // 8: daemon.ConnectionEvents.events:type_name -> daemon.ConnectionEvent
	27,  // 9: daemon.Connection.processInfo:type_name -> daemon.ProcessInfo
	168, // 10: daemon.Connection.refused:type_name -> daemon.ConnectionRefusal
	30,  // 11: daemon.DeprecatedWarnings.warnings:type_name -> daemon.DeprecatedWarning
	17,  // 12: daemon.OutboundList.outbounds:type_name -> daemon.GroupItem
	130, // 13: daemon.STUNTestProgress.stage:type_name -> daemon.ConnectionTestStage
	38,  // 14: daemon.TailscaleStatusUpdate.endpoints:type_name -> daemon.TailscaleEndpointStatus
	40,  // 15: daemon.TailscaleEndpointStatus.self:type_name -> daemon.TailscalePeer
	39,  // 16: daemon.TailscaleEndpointStatus.userGroups:type_name -> daemon.TailscaleUserGroup
	40,  // 17: daemon.TailscaleEndpointStatus.exitNode:type_name -> daemon.TailscalePeer
	40,  // 18: daemon.TailscaleUserGroup.peers:type_name -> daemon.TailscalePeer
	7,   // 19: daemon.TailscalePeer.path:type_name -> daemon.TailscalePeerPath
	49,  // 20: daemon.TailscaleSSHClientMessage.start:type_name -> daemon.TailscaleSSHStart
	50,  // 21: daemon.TailscaleSSHClientMessage.input:type_name -> daemon.TailscaleSSHInput
	51,  // 22: daemon.TailscaleSSHClientMessage.resize:type_name -> daemon.TailscaleSSHResize
	53,  // 23: daemon.TailscaleSSHServerMessage.authBanner:type_name -> daemon.TailscaleSSHAuthBanner
	54,  // 24: daemon.TailscaleSSHServerMessage.ready:type_name -> daemon.TailscaleSSHReady
	55,  // 25: daemon.TailscaleSSHServerMessage.output:type_name -> daemon.TailscaleSSHOutput
	56,  // 26: daemon.TailscaleSSHServerMessage.exit:type_name -> daemon.TailscaleSSHExit
	57,  // 27: daemon.TailscaleSSHServerMessage.error:type_name -> daemon.TailscaleSSHError
	61,  // 28: daemon.TaildropInbox.files:type_name -> daemon.TaildropFile
	62,  // 29: daemon.TaildropInbox.receiving:type_name -> daemon.TaildropReceivingFile
	64,  // 30: daemon.TaildropSendClientMessage.start:type_name -> daemon.TaildropSendStart
	66,  // 31: daemon.TaildropSendClientMessage.chunk:type_name -> daemon.TaildropFileChunk
	67,  // 32: daemon.TaildropSendClientMessage.fileDone:type_name -> daemon.TaildropFileDone
	65,  // 33: daemon.TaildropSendStart.files:type_name -> daemon.TaildropOutgoingFile
	69,  // 34: daemon.TaildropSendServerMessage.progress:type_name -> daemon.TaildropSendProgress
	77,  // 35: daemon.USBProviderMessage.attach:type_name -> daemon.USBDeviceAttach
	79,  // 36: daemon.USBProviderMessage.detach:type_name -> daemon.USBDeviceDetach
	82,  // 37: daemon.USBProviderMessage.urbResponse:type_name -> daemon.USBURBResponse
	80,  // 38: daemon.USBServerMessage.ready:type_name -> daemon.USBDeviceReady
	81,  // 39: daemon.USBServerMessage.urbRequest:type_name -> daemon.USBURBRequest
	84,  // 40: daemon.USBServerMessage.abort:type_name -> daemon.USBEndpointAbort
	85,  // 41: daemon.USBServerMessage.error:type_name -> daemon.USBError
	78,  // 42: daemon.USBDeviceDescriptor.interfaces:type_name -> daemon.USBInterface
	76,  // 43: daemon.USBDeviceAttach.descriptor:type_name -> daemon.USBDeviceDescriptor
	83,  // 44: daemon.USBURBRequest.isoPackets:type_name -> daemon.USBIsoPacket
	83,  // 45: daemon.USBURBResponse.isoPackets:type_name -> daemon.USBIsoPacket
	87,  // 46: daemon.USBIPServerStatusUpdate.servers:type_name -> daemon.USBIPServerStatus
	88,  // 47: daemon.USBIPServerStatus.devices:type_name -> daemon.USBSharedDevice
	76,  // 48: daemon.USBSharedDevice.descriptor:type_name -> daemon.USBDeviceDescriptor
	3,   // 49: daemon.USBSharedDevice.backend:type_name -> daemon.USBBackend
	2,   // 50: daemon.USBSharedDevice.state:type_name -> daemon.USBDeviceState
	90,  // 51: daemon.OpenConnectStatusUpdate.endpoints:type_name -> daemon.OpenConnectEndpointStatus
	92,  // 52: daemon.OpenConnectEndpointStatus.authChallenge:type_name -> daemon.OpenConnectAuthChallenge
	91,  // 53: daemon.OpenConnectEndpointStatus.tunnelInfo:type_name -> daemon.OpenConnectTunnelInfo
	105, // 54: daemon.OpenConnectAuthChallenge.form:type_name -> daemon.VPNAuthForm
	93,  // 55: daemon.OpenConnectAuthChallenge.browser:type_name -> daemon.OpenConnectBrowserRequest
	95,  // 56: daemon.OpenVPNStatusUpdate.endpoints:type_name -> daemon.OpenVPNEndpointStatus
	97,  // 57: daemon.OpenVPNEndpointStatus.challenge:type_name -> daemon.OpenVPNChallenge
	96,  // 58: daemon.OpenVPNEndpointStatus.tunnelInfo:type_name -> daemon.OpenVPNTunnelInfo
	100, // 59: daemon.VPNStatusUpdate.endpoints:type_name -> daemon.VPNEndpointStatus
	101, // 60: daemon.VPNEndpointStatus.tunnelInfo:type_name -> daemon.VPNTunnelInfo
	102, // 61: daemon.VPNEndpointStatus.authChallenge:type_name -> daemon.VPNAuthChallenge
	105, // 62: daemon.VPNAuthChallenge.form:type_name -> daemon.VPNAuthForm
	108, // 63: daemon.VPNAuthChallenge.browser:type_name -> daemon.VPNBrowserRequest
	103, // 64: daemon.VPNAuthChallenge.links:type_name -> daemon.VPNAuthLinks
	104, // 65: daemon.VPNAuthLinks.urls:type_name -> daemon.VPNAuthURL
	106, // 66: daemon.VPNAuthForm.fields:type_name -> daemon.VPNAuthFormField
	107, // 67: daemon.VPNAuthFormField.options:type_name -> daemon.VPNAuthFormChoice
	109, // 68: daemon.VPNBrowserRequest.callback:type_name -> daemon.VPNBrowserCallback
	110, // 69: daemon.VPNBrowserRequest.cookies:type_name -> daemon.VPNBrowserCookies
	111, // 70: daemon.VPNBrowserRequest.headers:type_name -> daemon.VPNBrowserHeaders
	187, // 71: daemon.VPNAuthFormResponse.values:type_name -> daemon.VPNAuthFormResponse.ValuesEntry
	112, // 72: daemon.VPNBrowserResult.cookies:type_name -> daemon.VPNBrowserCookie
	113, // 73: daemon.VPNBrowserResult.headers:type_name -> daemon.VPNBrowserHeader
	114, // 74: daemon.VPNAuthResponseSubmission.form:type_name -> daemon.VPNAuthFormResponse
	115, // 75: daemon.VPNAuthResponseSubmission.browser:type_name -> daemon.VPNBrowserResult
	119, // 76: daemon.NotificationEvent.send:type_name -> daemon.Notification
	120, // 77: daemon.NotificationEvent.cancel:type_name -> daemon.NotificationCancel
	123, // 78: daemon.GetURLViaOutboundRequest.headers:type_name -> daemon.HttpHeaderPair
	123, // 79: daemon.GetURLViaOutboundResponse.responseHeaders:type_name -> daemon.HttpHeaderPair
	126, // 80: daemon.GetURLViaOutboundResponse.redirects:type_name -> daemon.GetURLRedirect
	123, // 81: daemon.GetURLRedirect.responseHeaders:type_name -> daemon.HttpHeaderPair
	127, // 82: daemon.ConnectionTestRequest.source:type_name -> daemon.ConnectionTestSource
	4,   // 83: daemon.ConnectionTestRequest.depth:type_name -> daemon.ConnectionTestDepth
	123, // 84: daemon.ConnectionTestRequest.headers:type_name -> daemon.HttpHeaderPair
	5,   // 85: daemon.ConnectionTestStage.result:type_name -> daemon.ConnectionTestStageResult
	129, // 86: daemon.ConnectionTestStage.attrs:type_name -> daemon.ConnectionTestAttr
	6,   // 87: daemon.ConnectionTestFinding.level:type_name -> daemon.ConnectionTestFindingLevel
	129, // 88: daemon.ConnectionTestFinding.attrs:type_name -> daemon.ConnectionTestAttr
	131, // 89: daemon.ConnectionTestResult.findings:type_name -> daemon.ConnectionTestFinding
	123, // 90: daemon.ConnectionTestResult.responseHeaders:type_name -> daemon.HttpHeaderPair
	130, // 91: daemon.ConnectionTestProgress.stage:type_name -> daemon.ConnectionTestStage
	132, // 92: daemon.ConnectionTestProgress.result:type_name -> daemon.ConnectionTestResult
	134, // 93: daemon.RuleList.rules:type_name -> daemon.Rule
	27,  // 94: daemon.DnsQueryEvent.processInfo:type_name -> daemon.ProcessInfo
	139, // 95: daemon.DnsQueryEvent.answers:type_name -> daemon.DnsAnswer
	138, // 96: daemon.DnsQueryEvent.attempts:type_name -> daemon.DnsGroupAttempt
	142, // 97: daemon.PoolList.slots:type_name -> daemon.PoolSlot
	144, // 98: daemon.DnsGroupState.members:type_name -> daemon.DnsGroupMember
	145, // 99: daemon.DnsGroupList.groups:type_name -> daemon.DnsGroupState
	151, // 100: daemon.ChainState.positions:type_name -> daemon.ChainPosition
	158, // 101: daemon.WireGuardEndpointStatus.peers:type_name -> daemon.PeerStatus
	127, // 102: daemon.MatchRouteRequest.source:type_name -> daemon.ConnectionTestSource
	170, // 103: daemon.MatchRouteResponse.notEvaluated:type_name -> daemon.MatchRouteNotEvaluated
	100, // 104: daemon.NetBirdEndpointStatus.status:type_name -> daemon.VPNEndpointStatus
	174, // 105: daemon.NetBirdEndpointStatus.self:type_name -> daemon.NetBirdPeer
	174, // 106: daemon.NetBirdEndpointStatus.peers:type_name -> daemon.NetBirdPeer
	176, // 107: daemon.NetBirdEndpointStatus.exitNode:type_name -> daemon.NetBirdExitNodeStatus
	178, // 108: daemon.NetBirdEndpointStatus.exitNodes:type_name -> daemon.NetBirdNetwork
	178, // 109: daemon.NetBirdEndpointStatus.networks:type_name -> daemon.NetBirdNetwork
	175, // 110: daemon.NetBirdExitNodeStatus.selection:type_name -> daemon.NetBirdExitNodeSelection
	177, // 111: daemon.NetBirdExitNodeStatus.ipv4:type_name -> daemon.NetBirdActiveExitNode
	177, // 112: daemon.NetBirdExitNodeStatus.ipv6:type_name -> daemon.NetBirdActiveExitNode
	179, // 113: daemon.NetBirdNetwork.routes:type_name -> daemon.NetBirdNetworkRoute
	175, // 114: daemon.SetNetBirdExitNodeRequest.selection:type_name -> daemon.NetBirdExitNodeSelection
	0,   // 115: daemon.Log.Message.level:type_name -> daemon.LogLevel
	188, // 116: daemon.StartedService.GetVersion:input_type -> google.protobuf.Empty
	188, // 117: daemon.StartedService.SubscribeServiceStatus:input_type -> google.protobuf.Empty
	188, // 118: daemon.StartedService.SubscribeLog:input_type -> google.protobuf.Empty
	188, // 119: daemon.StartedService.GetDefaultLogLevel:input_type -> google.protobuf.Empty
	188, // 120: daemon.StartedService.ClearLogs:input_type -> google.protobuf.Empty
	11,  // 121: daemon.StartedService.SubscribeStatus:input_type -> daemon.SubscribeStatusRequest
	188, // 122: daemon.StartedService.SubscribeGroups:input_type -> google.protobuf.Empty
	188, // 123: daemon.StartedService.GetClashModeStatus:input_type -> google.protobuf.Empty
	188, // 124: daemon.StartedService.SubscribeClashMode:input_type -> google.protobuf.Empty
	21,  // 125: daemon.StartedService.SetClashMode:input_type -> daemon.ClashMode
	18,  // 126: daemon.StartedService.URLTest:input_type -> daemon.URLTestRequest
	19,  // 127: daemon.StartedService.SelectOutbound:input_type -> daemon.SelectOutboundRequest
	20,  // 128: daemon.StartedService.SetGroupExpand:input_type -> daemon.SetGroupExpandRequest
	23,  // 129: daemon.StartedService.SubscribeConnections:input_type -> daemon.SubscribeConnectionsRequest
	28,  // 130: daemon.StartedService.CloseConnection:input_type -> daemon.CloseConnectionRequest
	188, // 131: daemon.StartedService.CloseAllConnections:input_type -> google.protobuf.Empty
	188, // 132: daemon.StartedService.GetDeprecatedWarnings:input_type -> google.protobuf.Empty
	188, // 133: daemon.StartedService.GetStartedAt:input_type -> google.protobuf.Empty
	188, // 134: daemon.StartedService.SubscribeOutbounds:input_type -> google.protobuf.Empty
	33,  // 135: daemon.StartedService.StartNetworkQualityTest:input_type -> daemon.NetworkQualityTestRequest
	35,  // 136: daemon.StartedService.StartSTUNTest:input_type -> daemon.STUNTestRequest
	188, // 137: daemon.StartedService.SubscribeTailscaleStatus:input_type -> google.protobuf.Empty
	41,  // 138: daemon.StartedService.StartTailscalePing:input_type -> daemon.TailscalePingRequest
	43,  // 139: daemon.StartedService.SetTailscaleExitNode:input_type -> daemon.SetTailscaleExitNodeRequest
	44,  // 140: daemon.StartedService.TailscaleLogout:input_type -> daemon.TailscaleLogoutRequest
	45,  // 141: daemon.StartedService.TailscaleReauthenticate:input_type -> daemon.TailscaleReauthenticateRequest
	46,  // 142: daemon.StartedService.GetTailscaleCertificate:input_type -> daemon.TailscaleCertificateRequest
	48,  // 143: daemon.StartedService.StartTailscaleSSHSession:input_type -> daemon.TailscaleSSHClientMessage
	172, // 144: daemon.StartedService.SubscribeNetBirdStatus:input_type -> daemon.NetBirdStatusRequest
	180, // 145: daemon.StartedService.StartNetBirdPing:input_type -> daemon.NetBirdPingRequest
	182, // 146: daemon.StartedService.SetNetBirdExitNode:input_type -> daemon.SetNetBirdExitNodeRequest
	183, // 147: daemon.StartedService.SetNetBirdNetworks:input_type -> daemon.SetNetBirdNetworksRequest
	184, // 148: daemon.StartedService.NetBirdLogin:input_type -> daemon.NetBirdLoginRequest
	185, // 149: daemon.StartedService.NetBirdLogout:input_type -> daemon.NetBirdLogoutRequest
	58,  // 150: daemon.StartedService.SubscribeTaildropInbox:input_type -> daemon.SubscribeTaildropInboxRequest
	59,  // 151: daemon.StartedService.MarkTaildropInboxRead:input_type -> daemon.MarkTaildropInboxReadRequest
	63,  // 152: daemon.StartedService.SendTaildropFiles:input_type -> daemon.TaildropSendClientMessage
	70,  // 153: daemon.StartedService.DownloadTaildropFile:input_type -> daemon.DownloadTaildropFileRequest
	72,  // 154: daemon.StartedService.DeleteTaildropFile:input_type -> daemon.DeleteTaildropFileRequest
	73,  // 155: daemon.StartedService.CancelTaildropReceiving:input_type -> daemon.CancelTaildropReceivingRequest
	74,  // 156: daemon.StartedService.ProvideUSBDevices:input_type -> daemon.USBProviderMessage
	188, // 157: daemon.StartedService.SubscribeUSBIPServerStatus:input_type -> google.protobuf.Empty
	188, // 158: daemon.StartedService.SubscribeOpenConnectStatus:input_type -> google.protobuf.Empty
	116, // 159: daemon.StartedService.SubmitOpenConnectAuthResponse:input_type -> daemon.VPNAuthResponseSubmission
	117, // 160: daemon.StartedService.CancelOpenConnectAuthChallenge:input_type -> daemon.VPNAuthTarget
	188, // 161: daemon.StartedService.SubscribeOpenVPNStatus:input_type -> google.protobuf.Empty
	98,  // 162: daemon.StartedService.SubmitOpenVPNChallengeResponse:input_type -> daemon.OpenVPNChallengeSubmission
	117, // 163: daemon.StartedService.CancelOpenVPNChallenge:input_type -> daemon.VPNAuthTarget
	188, // 164: daemon.StartedService.SubscribeVPNStatus:input_type -> google.protobuf.Empty
	116, // 165: daemon.StartedService.SubmitVPNAuthResponse:input_type -> daemon.VPNAuthResponseSubmission
	117, // 166: daemon.StartedService.RequestVPNDeviceCode:input_type -> daemon.VPNAuthTarget
	117, // 167: daemon.StartedService.CancelVPNAuthChallenge:input_type -> daemon.VPNAuthTarget
	188, // 168: daemon.StartedService.SubscribeNotifications:input_type -> google.protobuf.Empty
	121, // 169: daemon.StartedService.URLTestOutbound:input_type -> daemon.URLTestOutboundRequest
	188, // 170: daemon.StartedService.GetRules:input_type -> google.protobuf.Empty
	188, // 171: daemon.StartedService.GetGroups:input_type -> google.protobuf.Empty
	141, // 172: daemon.StartedService.GetGroup:input_type -> daemon.GetGroupRequest
	188, // 173: daemon.StartedService.GetOutbounds:input_type -> google.protobuf.Empty
	136, // 174: daemon.StartedService.SubscribeDNSQueries:input_type -> daemon.SubscribeDNSQueriesRequest
	140, // 175: daemon.StartedService.GetPool:input_type -> daemon.GetPoolRequest
	188, // 176: daemon.StartedService.GetDNSGroups:input_type -> google.protobuf.Empty
	188, // 177: daemon.StartedService.GetRunningConfig:input_type -> google.protobuf.Empty
	124, // 178: daemon.StartedService.GetURLViaOutbound:input_type -> daemon.GetURLViaOutboundRequest
	188, // 179: daemon.StartedService.GetEffectiveConfig:input_type -> google.protobuf.Empty
	148, // 180: daemon.StartedService.GetOutboundConfig:input_type -> daemon.GetOutboundConfigRequest
	150, // 181: daemon.StartedService.GetChainStatus:input_type -> daemon.GetChainStatusRequest
	153, // 182: daemon.StartedService.SetChainPositionEnabled:input_type -> daemon.SetChainPositionEnabledRequest
	155, // 183: daemon.StartedService.SetEndpointEnabled:input_type -> daemon.SetEndpointEnabledRequest
	159, // 184: daemon.StartedService.GetWireGuardStatus:input_type -> daemon.WireGuardStatusRequest
	163, // 185: daemon.StartedService.GetTailscaleStatus:input_type -> daemon.TailscaleStatusRequest
	157, // 186: daemon.StartedService.TailscaleLogin:input_type -> daemon.TailscaleLoginRequest
	128, // 187: daemon.StartedService.StartConnectionTest:input_type -> daemon.ConnectionTestRequest
	164, // 188: daemon.StartedService.SetImpair:input_type -> daemon.SetImpairRequest
	165, // 189: daemon.StartedService.ScheduleImpair:input_type -> daemon.ScheduleImpairRequest
	166, // 190: daemon.StartedService.GetImpairStatus:input_type -> daemon.ImpairStatusRequest
	188, // 191: daemon.StartedService.ClearDNSCache:input_type -> google.protobuf.Empty
	161, // 192: daemon.StartedService.GetMasqueStatus:input_type -> daemon.MasqueStatusRequest
	169, // 193: daemon.StartedService.MatchRoute:input_type -> daemon.MatchRouteRequest
	9,   // 194: daemon.StartedService.GetVersion:output_type -> daemon.Version
	10,  // 195: daemon.StartedService.SubscribeServiceStatus:output_type -> daemon.ServiceStatus
	12,  // 196: daemon.StartedService.SubscribeLog:output_type -> daemon.Log
	13,  // 197: daemon.StartedService.GetDefaultLogLevel:output_type -> daemon.DefaultLogLevel
	188, // 198: daemon.StartedService.ClearLogs:output_type -> google.protobuf.Empty
	14,  // 199: daemon.StartedService.SubscribeStatus:output_type -> daemon.Status
	15,  // 200: daemon.StartedService.SubscribeGroups:output_type -> daemon.Groups
	22,  // 201: daemon.StartedService.GetClashModeStatus:output_type -> daemon.ClashModeStatus
	21,  // 202: daemon.StartedService.SubscribeClashMode:output_type -> daemon.ClashMode
	188, // 203: daemon.StartedService.SetClashMode:output_type -> google.protobuf.Empty
	188, // 204: daemon.StartedService.URLTest:output_type -> google.protobuf.Empty
	188, // 205: daemon.StartedService.SelectOutbound:output_type -> google.protobuf.Empty
	188, // 206: daemon.StartedService.SetGroupExpand:output_type -> google.protobuf.Empty
	25,  // 207: daemon.StartedService.SubscribeConnections:output_type -> daemon.ConnectionEvents
	188, // 208: daemon.StartedService.CloseConnection:output_type -> google.protobuf.Empty
	188, // 209: daemon.StartedService.CloseAllConnections:output_type -> google.protobuf.Empty
	29,  // 210: daemon.StartedService.GetDeprecatedWarnings:output_type -> daemon.DeprecatedWarnings
	31,  // 211: daemon.StartedService.GetStartedAt:output_type -> daemon.StartedAt
	32,  // 212: daemon.StartedService.SubscribeOutbounds:output_type -> daemon.OutboundList
	34,  // 213: daemon.StartedService.StartNetworkQualityTest:output_type -> daemon.NetworkQualityTestProgress
	36,  // 214: daemon.StartedService.StartSTUNTest:output_type -> daemon.STUNTestProgress
	37,  // 215: daemon.StartedService.SubscribeTailscaleStatus:output_type -> daemon.TailscaleStatusUpdate
	42,  // 216: daemon.StartedService.StartTailscalePing:output_type -> daemon.TailscalePingResponse
	188, // 217: daemon.StartedService.SetTailscaleExitNode:output_type -> google.protobuf.Empty
	188, // 218: daemon.StartedService.TailscaleLogout:output_type -> google.protobuf.Empty
	188, // 219: daemon.StartedService.TailscaleReauthenticate:output_type -> google.protobuf.Empty
	47,  // 220: daemon.StartedService.GetTailscaleCertificate:output_type -> daemon.TailscaleCertificate
	52,  // 221: daemon.StartedService.StartTailscaleSSHSession:output_type -> daemon.TailscaleSSHServerMessage
	173, // 222: daemon.StartedService.SubscribeNetBirdStatus:output_type -> daemon.NetBirdEndpointStatus
	181, // 223: daemon.StartedService.StartNetBirdPing:output_type -> daemon.NetBirdPingResponse
	188, // 224: daemon.StartedService.SetNetBirdExitNode:output_type -> google.protobuf.Empty
	188, // 225: daemon.StartedService.SetNetBirdNetworks:output_type -> google.protobuf.Empty
	188, // 226: daemon.StartedService.NetBirdLogin:output_type -> google.protobuf.Empty
	188, // 227: daemon.StartedService.NetBirdLogout:output_type -> google.protobuf.Empty
	60,  // 228: daemon.StartedService.SubscribeTaildropInbox:output_type -> daemon.TaildropInbox
	188, // 229: daemon.StartedService.MarkTaildropInboxRead:output_type -> google.protobuf.Empty
	68,  // 230: daemon.StartedService.SendTaildropFiles:output_type -> daemon.TaildropSendServerMessage
	71,  // 231: daemon.StartedService.DownloadTaildropFile:output_type -> daemon.DownloadTaildropFileChunk
	188, // 232: daemon.StartedService.DeleteTaildropFile:output_type -> google.protobuf.Empty
	188, // 233: daemon.StartedService.CancelTaildropReceiving:output_type -> google.protobuf.Empty
	75,  // 234: daemon.StartedService.ProvideUSBDevices:output_type -> daemon.USBServerMessage
	86,  // 235: daemon.StartedService.SubscribeUSBIPServerStatus:output_type -> daemon.USBIPServerStatusUpdate
	89,  // 236: daemon.StartedService.SubscribeOpenConnectStatus:output_type -> daemon.OpenConnectStatusUpdate
	188, // 237: daemon.StartedService.SubmitOpenConnectAuthResponse:output_type -> google.protobuf.Empty
	188, // 238: daemon.StartedService.CancelOpenConnectAuthChallenge:output_type -> google.protobuf.Empty
	94,  // 239: daemon.StartedService.SubscribeOpenVPNStatus:output_type -> daemon.OpenVPNStatusUpdate
	188, // 240: daemon.StartedService.SubmitOpenVPNChallengeResponse:output_type -> google.protobuf.Empty
	188, // 241: daemon.StartedService.CancelOpenVPNChallenge:output_type -> google.protobuf.Empty
	99,  // 242: daemon.StartedService.SubscribeVPNStatus:output_type -> daemon.VPNStatusUpdate
	188, // 243: daemon.StartedService.SubmitVPNAuthResponse:output_type -> google.protobuf.Empty
	188, // 244: daemon.StartedService.RequestVPNDeviceCode:output_type -> google.protobuf.Empty
	188, // 245: daemon.StartedService.CancelVPNAuthChallenge:output_type -> google.protobuf.Empty
	118, // 246: daemon.StartedService.SubscribeNotifications:output_type -> daemon.NotificationEvent
	122, // 247: daemon.StartedService.URLTestOutbound:output_type -> daemon.URLTestOutboundResponse
	135, // 248: daemon.StartedService.GetRules:output_type -> daemon.RuleList
	15,  // 249: daemon.StartedService.GetGroups:output_type -> daemon.Groups
	16,  // 250: daemon.StartedService.GetGroup:output_type -> daemon.Group
	32,  // 251: daemon.StartedService.GetOutbounds:output_type -> daemon.OutboundList
	137, // 252: daemon.StartedService.SubscribeDNSQueries:output_type -> daemon.DnsQueryEvent
	143, // 253: daemon.StartedService.GetPool:output_type -> daemon.PoolList
	146, // 254: daemon.StartedService.GetDNSGroups:output_type -> daemon.DnsGroupList
	147, // 255: daemon.StartedService.GetRunningConfig:output_type -> daemon.RunningConfig
	125, // 256: daemon.StartedService.GetURLViaOutbound:output_type -> daemon.GetURLViaOutboundResponse
	147, // 257: daemon.StartedService.GetEffectiveConfig:output_type -> daemon.RunningConfig
	149, // 258: daemon.StartedService.GetOutboundConfig:output_type -> daemon.OutboundConfig
	152, // 259: daemon.StartedService.GetChainStatus:output_type -> daemon.ChainState
	154, // 260: daemon.StartedService.SetChainPositionEnabled:output_type -> daemon.SetChainPositionEnabledResponse
	156, // 261: daemon.StartedService.SetEndpointEnabled:output_type -> daemon.SetEndpointEnabledResponse
	160, // 262: daemon.StartedService.GetWireGuardStatus:output_type -> daemon.WireGuardEndpointStatus
	38,  // 263: daemon.StartedService.GetTailscaleStatus:output_type -> daemon.TailscaleEndpointStatus
	188, // 264: daemon.StartedService.TailscaleLogin:output_type -> google.protobuf.Empty
	133, // 265: daemon.StartedService.StartConnectionTest:output_type -> daemon.ConnectionTestProgress
	167, // 266: daemon.StartedService.SetImpair:output_type -> daemon.ImpairStatus
	167, // 267: daemon.StartedService.ScheduleImpair:output_type -> daemon.ImpairStatus
	167, // 268: daemon.StartedService.GetImpairStatus:output_type -> daemon.ImpairStatus
	188, // 269: daemon.StartedService.ClearDNSCache:output_type -> google.protobuf.Empty
	162, // 270: daemon.StartedService.GetMasqueStatus:output_type -> daemon.MasqueEndpointStatus
	171, // 271: daemon.StartedService.MatchRoute:output_type -> daemon.MatchRouteResponse
	194, // [194:272] is the sub-list for method output_type
	116, // [116:194] is the sub-list for method input_type
	116, // [116:116] is the sub-list for extension type_name
	116, // [116:116] is the sub-list for extension extendee
	0,   // [0:116] is the sub-list for field type_name
}

func init() { file_daemon_started_service_proto_init() }
func file_daemon_started_service_proto_init() {
	if File_daemon_started_service_proto != nil {
		return
	}
	file_daemon_started_service_proto_msgTypes[3].OneofWrappers = []any{}
	file_daemon_started_service_proto_msgTypes[39].OneofWrappers = []any{
		(*TailscaleSSHClientMessage_Start)(nil),
		(*TailscaleSSHClientMessage_Input)(nil),
		(*TailscaleSSHClientMessage_Resize)(nil),
	}
	file_daemon_started_service_proto_msgTypes[43].OneofWrappers = []any{
		(*TailscaleSSHServerMessage_AuthBanner)(nil),
		(*TailscaleSSHServerMessage_Ready)(nil),
		(*TailscaleSSHServerMessage_Output)(nil),
		(*TailscaleSSHServerMessage_Exit)(nil),
		(*TailscaleSSHServerMessage_Error)(nil),
	}
	file_daemon_started_service_proto_msgTypes[54].OneofWrappers = []any{
		(*TaildropSendClientMessage_Start)(nil),
		(*TaildropSendClientMessage_Chunk)(nil),
		(*TaildropSendClientMessage_FileDone)(nil),
	}
	file_daemon_started_service_proto_msgTypes[59].OneofWrappers = []any{
		(*TaildropSendServerMessage_Progress)(nil),
		(*TaildropSendServerMessage_ReceivedBytes)(nil),
	}
	file_daemon_started_service_proto_msgTypes[65].OneofWrappers = []any{
		(*USBProviderMessage_Attach)(nil),
		(*USBProviderMessage_Detach)(nil),
		(*USBProviderMessage_UrbResponse)(nil),
	}
	file_daemon_started_service_proto_msgTypes[66].OneofWrappers = []any{
		(*USBServerMessage_Ready)(nil),
		(*USBServerMessage_UrbRequest)(nil),
		(*USBServerMessage_Abort)(nil),
		(*USBServerMessage_Error)(nil),
	}
	file_daemon_started_service_proto_msgTypes[83].OneofWrappers = []any{
		(*OpenConnectAuthChallenge_Form)(nil),
		(*OpenConnectAuthChallenge_Browser)(nil),
	}
	file_daemon_started_service_proto_msgTypes[93].OneofWrappers = []any{
		(*VPNAuthChallenge_Form)(nil),
		(*VPNAuthChallenge_Browser)(nil),
		(*VPNAuthChallenge_Links)(nil),
	}
	file_daemon_started_service_proto_msgTypes[99].OneofWrappers = []any{
		(*VPNBrowserRequest_Callback)(nil),
		(*VPNBrowserRequest_Cookies)(nil),
		(*VPNBrowserRequest_Headers)(nil),
	}
	file_daemon_started_service_proto_msgTypes[107].OneofWrappers = []any{
		(*VPNAuthResponseSubmission_Form)(nil),
		(*VPNAuthResponseSubmission_Browser)(nil),
	}
	file_daemon_started_service_proto_msgTypes[109].OneofWrappers = []any{
		(*NotificationEvent_Send)(nil),
		(*NotificationEvent_Cancel)(nil),
	}
	file_daemon_started_service_proto_msgTypes[124].OneofWrappers = []any{
		(*ConnectionTestProgress_Stage)(nil),
		(*ConnectionTestProgress_Result)(nil),
	}
	type x struct{}
	out := protoimpl.TypeBuilder{
		File: protoimpl.DescBuilder{
			GoPackagePath: reflect.TypeOf(x{}).PkgPath(),
			RawDescriptor: unsafe.Slice(unsafe.StringData(file_daemon_started_service_proto_rawDesc), len(file_daemon_started_service_proto_rawDesc)),
			NumEnums:      9,
			NumMessages:   179,
			NumExtensions: 0,
			NumServices:   1,
		},
		GoTypes:           file_daemon_started_service_proto_goTypes,
		DependencyIndexes: file_daemon_started_service_proto_depIdxs,
		EnumInfos:         file_daemon_started_service_proto_enumTypes,
		MessageInfos:      file_daemon_started_service_proto_msgTypes,
	}.Build()
	File_daemon_started_service_proto = out.File
	file_daemon_started_service_proto_goTypes = nil
	file_daemon_started_service_proto_depIdxs = nil
}
