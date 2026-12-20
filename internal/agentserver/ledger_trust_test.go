package agentserver

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/dynamicpb"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/api/coagent/agent/v1/agentv1connect"
	"github.com/pilat/coagent/internal/agentclient"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestRootOnlyCallsRefuseASubagent(t *testing.T) {
	for _, overHTTP := range []bool{false, true} {
		t.Run(map[bool]string{false: "inprocess", true: "http"}[overHTTP], func(t *testing.T) {
			record := &sessionwire.SessionRecord{
				ID:        3,
				ParentID:  2,
				RootID:    2,
				ProjectID: 7,
			}
			owner := &protocolLedgers{}
			server := newProtocolLedgerServer(record, owner)
			client := agentclient.New(protocolTransport(t, server, overHTTP), openTestTree(t, server, record.RootID))

			for _, tc := range protocolLedgerCases(record) {
				t.Run(tc.name, func(t *testing.T) {
					owner.reset()
					err := tc.call(t.Context(), client)

					if tc.rootOnly {
						require.EqualError(t, err, "session 3 is a subagent")
						assert.Empty(t, owner.recorded())

						return
					}

					require.NoError(t, err)
					assert.Equal(t, []protocolLedgerCall{tc.want}, owner.recorded())
				})
			}
		})
	}
}

func TestListedMCPServersCarryNoVariableValue(t *testing.T) {
	for _, overHTTP := range []bool{false, true} {
		t.Run(map[bool]string{false: "inprocess", true: "http"}[overHTTP], func(t *testing.T) {
			record := &sessionwire.SessionRecord{
				ID:        2,
				ProjectID: 7,
			}
			owner := &protocolLedgers{
				globals: []sessionwire.MCPServer{{
					Name:    "global",
					Command: "run-global",
					Env: map[string]string{
						"ZEBRA": "private-zebra-value",
						"ALPHA": "private-alpha-value",
					},
					Enabled: true,
				}},
				project: []sessionwire.MCPServer{{
					Name:    "project",
					Command: "run-project",
					Env:     map[string]string{"TOKEN": "${PRIVATE_TOKEN_REFERENCE}"},
				}},
			}
			server := newProtocolLedgerServer(record, owner)
			client := agentv1connect.NewMcpRegistryServiceClient(
				bearerClient(protocolTransport(t, server, overHTTP), openTestTree(t, server, record.ID)),
			)
			response, err := client.ListMcpServers(t.Context(), &agentv1.ListMcpServersRequest{SessionId: record.ID})
			require.NoError(t, err)
			require.Len(t, response.GetGlobals(), 1)
			require.Len(t, response.GetProject(), 1)
			assert.Equal(t, []string{"ALPHA", "ZEBRA"}, response.GetGlobals()[0].GetEnvNames())
			assert.Equal(t, []string{"TOKEN"}, response.GetProject()[0].GetEnvNames())
			binary, err := proto.Marshal(response)
			require.NoError(t, err)
			json, err := protojson.Marshal(response)
			require.NoError(t, err)
			for _, value := range []string{"private-zebra-value", "private-alpha-value", "${PRIVATE_TOKEN_REFERENCE}"} {
				assert.NotContains(t, string(binary), value)
				assert.NotContains(t, string(json), value)
				assert.NotContains(t, response.String(), value)
			}
		})
	}
}

func setLedgerRequestKind(request *dynamicpb.Message, method protoreflect.MethodDescriptor) {
	var name protoreflect.Name

	switch method.Name() {
	case "AddSchedule":
		name = "recurring"
	case "ChangeMcpServer":
		name = "remove"
	case "ChangeBudget":
		name = "clear"
	default:
		return
	}

	request.Mutable(method.Input().Fields().ByName(name))
}
