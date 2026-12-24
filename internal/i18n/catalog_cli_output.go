package i18n

const (
	CLIOutputSessionsRewindDone               Key = "cli.output.sessions.rewindDone"
	CLIOutputSessionsRewindTitle              Key = "cli.output.sessions.rewindTitle"
	CLIOutputSessionsLineSession              Key = "cli.output.sessions.lineSession"
	CLIOutputSessionsLineTarget               Key = "cli.output.sessions.lineTarget"
	CLIOutputSessionsLineKept                 Key = "cli.output.sessions.lineKept"
	CLIOutputSessionsLineDropped              Key = "cli.output.sessions.lineDropped"
	CLIOutputSessionsCompactTitle             Key = "cli.output.sessions.compactTitle"
	CLIOutputSessionsLineCompactable          Key = "cli.output.sessions.lineCompactable"
	CLIOutputSessionsLinePreserved            Key = "cli.output.sessions.linePreserved"
	CLIOutputSessionsLinePromptChars          Key = "cli.output.sessions.linePromptChars"
	CLIOutputSessionsLineTruncatedYes         Key = "cli.output.sessions.lineTruncatedYes"
	CLIOutputSessionsLineTruncatedNo          Key = "cli.output.sessions.lineTruncatedNo"
	CLIOutputSessionsNoneFound                Key = "cli.output.sessions.noneFound"
	CLIOutputSessionsListTitle                Key = "cli.output.sessions.listTitle"
	CLIOutputSessionsTreeTitle                Key = "cli.output.sessions.treeTitle"
	CLIOutputSessionsRmDeleted                Key = "cli.output.sessions.rmDeleted"
	CLIOutputSessionsPruneDone                Key = "cli.output.sessions.pruneDone"
	CLIOutputSessionsPruneDryRun              Key = "cli.output.sessions.pruneDryRun"
	CLIOutputSessionsPruneSkipped             Key = "cli.output.sessions.pruneSkipped"
	CLIOutputUsageGateway                     Key = "cli.output.usage.gateway"
	CLIOutputUsageReportTitle                 Key = "cli.output.usage.reportTitle"
	CLIOutputUsageHeaderDate                  Key = "cli.output.usage.headerDate"
	CLIOutputUsageHeaderRequests              Key = "cli.output.usage.headerRequests"
	CLIOutputUsageHeaderTokens                Key = "cli.output.usage.headerTokens"
	CLIOutputUsageHeaderCost                  Key = "cli.output.usage.headerCost"
	CLIOutputUsageNetLOC                      Key = "cli.output.usage.netLOC"
	CLIOutputUsageTokensPerNetLOC             Key = "cli.output.usage.tokensPerNetLOC"
	CLIOutputUsageCostPerNetLOC               Key = "cli.output.usage.costPerNetLOC"
	CLIOutputUsageTokensPerNetLOCNA           Key = "cli.output.usage.tokensPerNetLOCNA"
	CLIOutputUsageCostPerNetLOCNA             Key = "cli.output.usage.costPerNetLOCNA"
	CLIOutputLineRoot                         Key = "cli.output.line.root"
	CLIOutputLineName                         Key = "cli.output.line.name"
	CLIOutputLinePath                         Key = "cli.output.line.path"
	CLIOutputLineSource                       Key = "cli.output.line.source"
	CLIOutputLineHash                         Key = "cli.output.line.hash"
	CLIOutputLineManifest                     Key = "cli.output.line.manifest"
	CLIOutputLineError                        Key = "cli.output.line.error"
	CLIOutputStateEnabled                     Key = "cli.output.state.enabled"
	CLIOutputStateDisabled                    Key = "cli.output.state.disabled"
	CLIOutputHashDriftYes                     Key = "cli.output.hashDrift.yes"
	CLIOutputHashDriftNo                      Key = "cli.output.hashDrift.no"
	CLIOutputWorkflowsWorktreeTitle           Key = "cli.output.workflows.worktreeTitle"
	CLIOutputWorkflowsLineReused              Key = "cli.output.workflows.lineReused"
	CLIOutputWorkflowsLinePath                Key = "cli.output.workflows.linePath"
	CLIOutputWorkflowsLineRepo                Key = "cli.output.workflows.lineRepo"
	CLIOutputWorkflowsReleased                Key = "cli.output.workflows.released"
	CLIOutputWorktreeExitNotice               Key = "cli.output.worktree.exitNotice"
	CLIOutputWorkflowsVerifyTitle             Key = "cli.output.workflows.verifyTitle"
	CLIOutputWorkflowsVerifySummary           Key = "cli.output.workflows.verifySummary"
	CLIOutputWorkflowsVerifyNone              Key = "cli.output.workflows.verifyNone"
	CLIOutputWorkflowsVerifyStatusPass        Key = "cli.output.workflows.verifyStatusPass"
	CLIOutputWorkflowsVerifyStatusFail        Key = "cli.output.workflows.verifyStatusFail"
	CLIOutputWorkflowsVerifyStatusError       Key = "cli.output.workflows.verifyStatusError"
	CLIOutputWorkflowsVerifyFailure           Key = "cli.output.workflows.verifyFailure"
	CLIOutputWorkflowsVerifyFailureIn         Key = "cli.output.workflows.verifyFailureIn"
	CLIOutputWorkflowsVerifyErrorLine         Key = "cli.output.workflows.verifyErrorLine"
	CLIOutputWorkflowsTestsLine               Key = "cli.output.workflows.testsLine"
	CLIOutputWorkflowsTestsLineSkipped        Key = "cli.output.workflows.testsLineSkipped"
	CLIOutputWorkflowsLoopTitle               Key = "cli.output.workflows.loopTitle"
	CLIOutputWorkflowsLoopAttempts            Key = "cli.output.workflows.loopAttempts"
	CLIOutputWorkflowsLoopStop                Key = "cli.output.workflows.loopStop"
	CLIOutputWorkflowsLoopAttemptPass         Key = "cli.output.workflows.loopAttemptPass"
	CLIOutputWorkflowsLoopAttemptFail         Key = "cli.output.workflows.loopAttemptFail"
	CLIOutputWorkflowsLoopErrorLine           Key = "cli.output.workflows.loopErrorLine"
	CLIOutputWorkflowsRemediationLine         Key = "cli.output.workflows.remediationLine"
	CLIOutputWorkflowsRemediationApplied      Key = "cli.output.workflows.remediationApplied"
	CLIOutputWorkflowsRemediationNot          Key = "cli.output.workflows.remediationNotApplied"
	CLIOutputWorkflowsRemediationWith         Key = "cli.output.workflows.remediationWithDetails"
	CLIOutputWorkflowsRemediationNotWith      Key = "cli.output.workflows.remediationNotWithDetails"
	CLIOutputWorkflowsChangesTitle            Key = "cli.output.workflows.changesTitle"
	CLIOutputWorkflowsFilesChanged            Key = "cli.output.workflows.filesChanged"
	CLIOutputWorkflowsCleanLine               Key = "cli.output.workflows.cleanLine"
	CLIOutputWorkflowsCommitTitle             Key = "cli.output.workflows.commitTitle"
	CLIOutputWorkflowsLineMessage             Key = "cli.output.workflows.lineMessage"
	CLIOutputWorkflowsCommittedLine           Key = "cli.output.workflows.committedLine"
	CLIOutputWorkflowsGeneratingCommit        Key = "cli.output.workflows.generatingCommit"
	CLIOutputWorkflowsBranchPushed            Key = "cli.output.workflows.branchPushed"
	CLIOutputWorkflowsBranchPushedDry         Key = "cli.output.workflows.branchPushedDry"
	CLIOutputWorkflowsBranchCreated           Key = "cli.output.workflows.branchCreated"
	CLIOutputWorkflowsGeneratingBranch        Key = "cli.output.workflows.generatingBranch"
	CLIOutputWorkflowsSendingUpstream         Key = "cli.output.workflows.sendingUpstream"
	CLIOutputWorkflowsEmptyCommitMessage      Key = "cli.output.workflows.emptyCommitMessage"
	CLIOutputBackendsMCPServers               Key = "cli.output.backends.mcpServers"
	CLIOutputBackendsDoctorTitle              Key = "cli.output.backends.doctorTitle"
	CLIOutputBackendsDoctorOverall            Key = "cli.output.backends.doctorOverall"
	CLIOutputBackendsDoctorAction             Key = "cli.output.backends.doctorAction"
	CLIOutputBackendsStatusPass               Key = "cli.output.backends.statusPass"
	CLIOutputBackendsStatusWarn               Key = "cli.output.backends.statusWarn"
	CLIOutputBackendsStatusFail               Key = "cli.output.backends.statusFail"
	CLIOutputDistributionSkillUpdated         Key = "cli.output.distribution.skillUpdated"
	CLIOutputDistributionSkillInstalled       Key = "cli.output.distribution.skillInstalled"
	CLIOutputDistributionSkillRemoved         Key = "cli.output.distribution.skillRemoved"
	CLIOutputDistributionPluginUpdated        Key = "cli.output.distribution.pluginUpdated"
	CLIOutputDistributionPluginInstalled      Key = "cli.output.distribution.pluginInstalled"
	CLIOutputDistributionPluginActivation     Key = "cli.output.distribution.pluginActivation"
	CLIOutputDistributionPluginRemoved        Key = "cli.output.distribution.pluginRemoved"
	CLIOutputDistributionStateEnabled         Key = "cli.output.distribution.stateEnabled"
	CLIOutputDistributionStateDisabled        Key = "cli.output.distribution.stateDisabled"
	CLIOutputDistributionLineTools            Key = "cli.output.distribution.lineTools"
	CLIOutputDistributionLineLockSource       Key = "cli.output.distribution.lineLockSource"
	CLIOutputDistributionLineLockHash         Key = "cli.output.distribution.lineLockHash"
	CLIOutputDistributionLineEntry            Key = "cli.output.distribution.lineEntry"
	CLIOutputDistributionToolCreated          Key = "cli.output.distribution.toolCreated"
	CLIOutputDistributionNextStepsTitle       Key = "cli.output.distribution.nextStepsTitle"
	CLIOutputDistributionNextStep1            Key = "cli.output.distribution.nextStep1"
	CLIOutputDistributionNextStep2            Key = "cli.output.distribution.nextStep2"
	CLIOutputDistributionNextStep3            Key = "cli.output.distribution.nextStep3"
	CLIOutputDistributionToolboxNone          Key = "cli.output.distribution.toolboxNone"
	CLIOutputDistributionToolboxTitle         Key = "cli.output.distribution.toolboxTitle"
	CLIOutputDistributionToolboxDiag          Key = "cli.output.distribution.toolboxDiagnostics"
	CLIOutputRepoInfoLabelFiles               Key = "cli.output.repoinfo.labelFiles"
	CLIOutputRepoInfoLabelDirs                Key = "cli.output.repoinfo.labelDirs"
	CLIOutputRepoInfoLabelLOC                 Key = "cli.output.repoinfo.labelLOC"
	CLIOutputRepoInfoLabelLanguage            Key = "cli.output.repoinfo.labelLanguage"
	CLIOutputRepoInfoLabelRemote              Key = "cli.output.repoinfo.labelRemote"
	CLIOutputRepoInfoLabelAge                 Key = "cli.output.repoinfo.labelAge"
	CLIOutputRepoInfoLabelContributors        Key = "cli.output.repoinfo.labelContributors"
	CLIOutputRepoInfoLabelPace                Key = "cli.output.repoinfo.labelPace"
	CLIOutputRepoInfoLabelBuild               Key = "cli.output.repoinfo.labelBuild"
	CLIOutputRepoInfoLabelTest                Key = "cli.output.repoinfo.labelTest"
	CLIOutputRepoInfoDirsValue                Key = "cli.output.repoinfo.dirsValue"
	CLIOutputRepoInfoLanguagesTitle           Key = "cli.output.repoinfo.languagesTitle"
	CLIOutputRepoInfoMoreLanguages            Key = "cli.output.repoinfo.moreLanguages"
	CLIOutputRepoInfoFileOne                  Key = "cli.output.repoinfo.fileOne"
	CLIOutputRepoInfoFileOther                Key = "cli.output.repoinfo.fileOther"
	CLIOutputRepoInfoAgeOne                   Key = "cli.output.repoinfo.ageOne"
	CLIOutputRepoInfoAgeOther                 Key = "cli.output.repoinfo.ageOther"
	CLIOutputRepoInfoPackageOne               Key = "cli.output.repoinfo.packageOne"
	CLIOutputRepoInfoPackageOther             Key = "cli.output.repoinfo.packageOther"
	CLIOutputRepoInfoWorkspaceNone            Key = "cli.output.repoinfo.workspaceNone"
	CLIOutputRepoInfoContributorsValue        Key = "cli.output.repoinfo.contributorsValue"
	CLIOutputRepoInfoVelocityValue            Key = "cli.output.repoinfo.velocityValue"
	CLIOutputProviderAdded                    Key = "cli.output.provider.added"
	CLIOutputProviderCheckReport              Key = "cli.output.provider.checkReport"
	CLIOutputProviderConnectivityLine         Key = "cli.output.provider.connectivityLine"
	CLIOutputProviderNextLine                 Key = "cli.output.provider.nextLine"
	CLIOutputProviderModelsTitle              Key = "cli.output.provider.modelsTitle"
	CLIOutputProviderModelsFound              Key = "cli.output.provider.modelsFound"
	CLIOutputProviderNextExec                 Key = "cli.output.provider.nextExec"
	CLIOutputProviderSetupPlanTitle           Key = "cli.output.provider.setupPlanTitle"
	CLIOutputProviderSetupPlanEnv             Key = "cli.output.provider.setupPlanEnv"
	CLIOutputProviderSetupPlanCommands        Key = "cli.output.provider.setupPlanCommands"
	CLIOutputProviderActiveLine               Key = "cli.output.provider.activeLine"
	CLIOutputProviderRemoved                  Key = "cli.output.provider.removed"
	CLIOutputProviderKeyDeleted               Key = "cli.output.provider.keyDeleted"
	CLIOutputProviderOAuthDeleted             Key = "cli.output.provider.oauthDeleted"
	CLIOutputProviderRenamed                  Key = "cli.output.provider.renamed"
	CLIOutputProviderOAuthMoved               Key = "cli.output.provider.oauthMoved"
	CLIOutputProviderUnpersistedUse           Key = "cli.output.provider.unpersistedUse"
	CLIOutputProviderUnpersistedRemove        Key = "cli.output.provider.unpersistedRemove"
	CLIOutputProviderUnpersistedRename        Key = "cli.output.provider.unpersistedRename"
	CLIOutputProviderDetectTitle              Key = "cli.output.provider.detectTitle"
	CLIOutputProviderDetectNoneRunning        Key = "cli.output.provider.detectNoneRunning"
	CLIOutputProviderDetectModelsLine         Key = "cli.output.provider.detectModelsLine"
	CLIOutputProviderDetectProviders          Key = "cli.output.provider.detectProviders"
	CLIOutputProviderDetectNoneConfigured     Key = "cli.output.provider.detectNoneConfigured"
	CLIOutputProviderDetectUnnamed            Key = "cli.output.provider.detectUnnamed"
	CLIOutputProviderDetectActive             Key = "cli.output.provider.detectActive"
	CLIOutputProviderDetectReady              Key = "cli.output.provider.detectReady"
	CLIOutputAccountBalance                   Key = "cli.output.account.balance"
	CLIOutputAccountKeyInfo                   Key = "cli.output.account.keyInfo"
	CLIOutputAccountModelsAll                 Key = "cli.output.account.modelsAll"
	CLIOutputCommandCenterMethodOAuth         Key = "cli.output.commandCenter.methodOAuth"
	CLIOutputCommandCenterMethodAgent         Key = "cli.output.commandCenter.methodAgent"
	CLIOutputCommandCenterMethodAPIKey        Key = "cli.output.commandCenter.methodAPIKey"
	CLIOutputCommandCenterStateConnected      Key = "cli.output.commandCenter.stateConnected"
	CLIOutputCommandCenterStateInstalled      Key = "cli.output.commandCenter.stateInstalled"
	CLIOutputCommandCenterStateExpired        Key = "cli.output.commandCenter.stateExpired"
	CLIOutputCommandCenterStateMissing        Key = "cli.output.commandCenter.stateMissing"
	CLIOutputCommandCenterStateBinding        Key = "cli.output.commandCenter.stateBinding"
	CLIOutputCommandCenterStateLine           Key = "cli.output.commandCenter.stateLine"
	CLIOutputCommandCenterStateSegment        Key = "cli.output.commandCenter.stateSegment"
	CLIOutputCommandCenterPricingLine         Key = "cli.output.commandCenter.pricingLine"
	CLIOutputCommandCenterAcceptsBonus        Key = "cli.output.commandCenter.acceptsBonus"
	CLIOutputCommandCenterOffer               Key = "cli.output.commandCenter.offer"
	CLIOutputCommandCenterOfferDiscount       Key = "cli.output.commandCenter.offerDiscount"
	CLIOutputCommandCenterCapabilities        Key = "cli.output.commandCenter.capabilities"
	CLIOutputTrustAdded                       Key = "cli.output.trust.added"
	CLIOutputTrustNone                        Key = "cli.output.trust.none"
	CLIOutputTrustRemoved                     Key = "cli.output.trust.removed"
	CLIOutputCronCreated                      Key = "cli.output.cron.created"
	CLIOutputCronNone                         Key = "cli.output.cron.none"
	CLIOutputCronListLine                     Key = "cli.output.cron.listLine"
	CLIOutputCronStatusActive                 Key = "cli.output.cron.statusActive"
	CLIOutputCronStatusPaused                 Key = "cli.output.cron.statusPaused"
	CLIOutputCronRemovedLine                  Key = "cli.output.cron.removedLine"
	CLIOutputCronPausedLine                   Key = "cli.output.cron.pausedLine"
	CLIOutputCronResumed                      Key = "cli.output.cron.resumed"
	CLIOutputCronStopped                      Key = "cli.output.cron.stopped"
	CLIOutputCronRanRemoved                   Key = "cli.output.cron.ranRemoved"
	CLIOutputCronRanNext                      Key = "cli.output.cron.ranNext"
	CLIOutputDaemonAlreadyRunning             Key = "cli.output.daemon.alreadyRunning"
	CLIOutputDaemonStarted                    Key = "cli.output.daemon.started"
	CLIOutputDaemonNotRunning                 Key = "cli.output.daemon.notRunning"
	CLIOutputDaemonStopped                    Key = "cli.output.daemon.stopped"
	CLIOutputDaemonStatusLine                 Key = "cli.output.daemon.statusLine"
	CLIOutputDaemonPoolLine                   Key = "cli.output.daemon.poolLine"
	CLIOutputDaemonSessionLine                Key = "cli.output.daemon.sessionLine"
	CLIOutputDaemonRemoteBridge               Key = "cli.output.daemon.remoteBridge"
	CLIOutputDaemonLinkShow                   Key = "cli.output.daemon.linkShow"
	CLIOutputDaemonLinkSent                   Key = "cli.output.daemon.linkSent"
	CLIOutputDaemonLinkRunHint                Key = "cli.output.daemon.linkRunHint"
	CLIOutputDaemonLinkSaved                  Key = "cli.output.daemon.linkSaved"
	CLIOutputRolesSetDone                     Key = "cli.output.roles.setDone"
	CLIOutputRolesUnsetDone                   Key = "cli.output.roles.unsetDone"
	CLIOutputRolesDefaultStatus               Key = "cli.output.roles.defaultStatus"
	CLIOutputRolesTaskDescription             Key = "cli.output.roles.taskDescription"
	CLIOutputRolesPlanDescription             Key = "cli.output.roles.planDescription"
	CLIOutputRolesCompactionDescription       Key = "cli.output.roles.compactionDescription"
	CLIOutputRolesSpecDescription             Key = "cli.output.roles.specDescription"
	CLIOutputRolesBTWDescription              Key = "cli.output.roles.btwDescription"
	CLIOutputRolesFastDescription             Key = "cli.output.roles.fastDescription"
	CLIOutputSpecialistCreated                Key = "cli.output.specialist.created"
	CLIOutputSpecialistDeleted                Key = "cli.output.specialist.deleted"
	CLIOutputSpecialistEdited                 Key = "cli.output.specialist.edited"
	CLIOutputSpecialistListTitle              Key = "cli.output.specialist.listTitle"
	CLIOutputSpecialistListWarning            Key = "cli.output.specialist.listWarning"
	CLIOutputSpecialistListNone               Key = "cli.output.specialist.listNone"
	CLIOutputSpecialistListTools              Key = "cli.output.specialist.listTools"
	CLIOutputSpecialistListWarnings           Key = "cli.output.specialist.listWarnings"
	CLIOutputSpecialistToolsDefault           Key = "cli.output.specialist.toolsDefault"
	CLIOutputHooksSaved                       Key = "cli.output.hooks.saved"
	CLIOutputHooksRemoved                     Key = "cli.output.hooks.removed"
	CLIOutputHooksNoneConfigured              Key = "cli.output.hooks.noneConfigured"
	CLIOutputHooksEnabledNow                  Key = "cli.output.hooks.enabledNow"
	CLIOutputHooksDisabledNow                 Key = "cli.output.hooks.disabledNow"
	CLIOutputHooksListTitleEnabled            Key = "cli.output.hooks.listTitleEnabled"
	CLIOutputHooksListTitleDisabled           Key = "cli.output.hooks.listTitleDisabled"
	CLIOutputHooksListNone                    Key = "cli.output.hooks.listNone"
	CLIOutputHooksListDiagnostics             Key = "cli.output.hooks.listDiagnostics"
	CLIOutputPluginsListNone                  Key = "cli.output.plugins.listNone"
	CLIOutputPluginsListTitle                 Key = "cli.output.plugins.listTitle"
	CLIOutputPluginsCountToolOne              Key = "cli.output.plugins.countToolOne"
	CLIOutputPluginsCountToolOther            Key = "cli.output.plugins.countToolOther"
	CLIOutputPluginsCountPromptOne            Key = "cli.output.plugins.countPromptOne"
	CLIOutputPluginsCountPromptOther          Key = "cli.output.plugins.countPromptOther"
	CLIOutputPluginsCountSkillOne             Key = "cli.output.plugins.countSkillOne"
	CLIOutputPluginsCountSkillOther           Key = "cli.output.plugins.countSkillOther"
	CLIOutputPluginsCountHookOne              Key = "cli.output.plugins.countHookOne"
	CLIOutputPluginsCountHookOther            Key = "cli.output.plugins.countHookOther"
	CLIOutputPluginsMetaAuthor                Key = "cli.output.plugins.metaAuthor"
	CLIOutputPluginsMetaLicense               Key = "cli.output.plugins.metaLicense"
	CLIOutputPluginsMetaKeywords              Key = "cli.output.plugins.metaKeywords"
	CLIOutputPluginsListDiagnostics           Key = "cli.output.plugins.listDiagnostics"
	CLIOutputMCPServerAdded                   Key = "cli.output.mcp.serverAdded"
	CLIOutputMCPServerUpdated                 Key = "cli.output.mcp.serverUpdated"
	CLIOutputMCPServerRemoved                 Key = "cli.output.mcp.serverRemoved"
	CLIOutputMCPServerNoneConfigured          Key = "cli.output.mcp.serverNoneConfigured"
	CLIOutputMCPServerNowEnabled              Key = "cli.output.mcp.serverNowEnabled"
	CLIOutputMCPServerNowDisabled             Key = "cli.output.mcp.serverNowDisabled"
	CLIOutputMCPServerAlreadyEnabled          Key = "cli.output.mcp.serverAlreadyEnabled"
	CLIOutputMCPServerAlreadyDisabled         Key = "cli.output.mcp.serverAlreadyDisabled"
	CLIOutputMCPServerUnreachableDetail       Key = "cli.output.mcp.serverUnreachableDetail"
	CLIOutputMCPServerAccessible              Key = "cli.output.mcp.serverAccessible"
	CLIOutputMCPServerNotProject              Key = "cli.output.mcp.serverNotProject"
	CLIOutputMCPServerApproved                Key = "cli.output.mcp.serverApproved"
	CLIOutputMCPApproveCmdLine                Key = "cli.output.mcp.approveCmdLine"
	CLIOutputMCPApproveToolsAllowed           Key = "cli.output.mcp.approveToolsAllowed"
	CLIOutputMCPApproveToolsBlocked           Key = "cli.output.mcp.approveToolsBlocked"
	CLIOutputMCPToolsNone                     Key = "cli.output.mcp.toolsNone"
	CLIOutputMCPToolsTitle                    Key = "cli.output.mcp.toolsTitle"
	CLIOutputMCPServersNone                   Key = "cli.output.mcp.serversNone"
	CLIOutputMCPServersTitle                  Key = "cli.output.mcp.serversTitle"
	CLIOutputMCPServersUnverified             Key = "cli.output.mcp.serversUnverified"
	CLIOutputMCPServersPending                Key = "cli.output.mcp.serversPending"
	CLIOutputMCPPermsRevokedTool              Key = "cli.output.mcp.permsRevokedTool"
	CLIOutputMCPPermsRevokedServer            Key = "cli.output.mcp.permsRevokedServer"
	CLIOutputMCPPermsCleared                  Key = "cli.output.mcp.permsCleared"
	CLIOutputFFmpegVersionUnknown             Key = "cli.output.ffmpeg.versionUnknown"
	CLIOutputFFmpegDownloading                Key = "cli.output.ffmpeg.downloading"
	CLIOutputFFmpegReady                      Key = "cli.output.ffmpeg.ready"
	CLIOutputLoginAPIKeySaved                 Key = "cli.output.login.apiKeySaved"
	CLIOutputLoginOAuthDone                   Key = "cli.output.login.oauthDone"
	CLIOutputLoginKeyPromptQG                 Key = "cli.output.login.keyPromptQG"
	CLIOutputLoginKeyPromptFor                Key = "cli.output.login.keyPromptFor"
	CLIOutputProviderConnectAPIKeySaved       Key = "cli.output.providerConnect.apiKeySaved"
	CLIOutputProviderConnectAgentDone         Key = "cli.output.providerConnect.agentDone"
	CLIOutputProviderDisconnectAgent          Key = "cli.output.providerConnect.disconnectAgent"
	CLIOutputProviderDisconnectAPIKey         Key = "cli.output.providerConnect.disconnectAPIKey"
	CLIOutputProviderConnectLineActive        Key = "cli.output.providerConnect.lineActive"
	CLIOutputProviderConnectLineInactive      Key = "cli.output.providerConnect.lineInactive"
	CLIOutputProviderConnectMethodAPIKey      Key = "cli.output.providerConnect.methodAPIKey"
	CLIOutputProviderConnectMethodOAuth       Key = "cli.output.providerConnect.methodOAuth"
	CLIOutputProviderConnectMethodAgent       Key = "cli.output.providerConnect.methodAgent"
	CLIOutputAuthLogoutNone                   Key = "cli.output.auth.logoutNone"
	CLIOutputAuthLogoutDone                   Key = "cli.output.auth.logoutDone"
	CLIOutputAuthTokenRenewed                 Key = "cli.output.auth.tokenRenewed"
	CLIOutputAuthWatching                     Key = "cli.output.auth.watching"
	CLIOutputAuthResetDone                    Key = "cli.output.auth.resetDone"
	CLIOutputMCPOAuthSaved                    Key = "cli.output.mcpOAuth.saved"
	CLIOutputMCPOAuthRemoved                  Key = "cli.output.mcpOAuth.removed"
	CLIOutputMCPOAuthNoneStored               Key = "cli.output.mcpOAuth.noneStored"
	CLIOutputSkillsListNone                   Key = "cli.output.skills.listNone"
	CLIOutputProviderAccountsNone             Key = "cli.output.providerAccounts.none"
	CLIOutputProviderAccountsConnected        Key = "cli.output.providerAccounts.connected"
	CLIOutputProviderAccountsDisconnected     Key = "cli.output.providerAccounts.disconnected"
	CLIOutputProviderAccountsInUse            Key = "cli.output.providerAccounts.inUse"
	CLIOutputProviderAccountsCreated          Key = "cli.output.providerAccounts.created"
	CLIOutputProviderAccountsLoginSkip        Key = "cli.output.providerAccounts.loginSkipped"
	CLIOutputProviderAccountsLoginState       Key = "cli.output.providerAccounts.loginState"
	CLIOutputProviderAccountsUseSystem        Key = "cli.output.providerAccounts.useSystem"
	CLIOutputProviderAccountsUse              Key = "cli.output.providerAccounts.use"
	CLIOutputProviderAccountsRenamed          Key = "cli.output.providerAccounts.renamed"
	CLIOutputProviderAccountsRemoveDry        Key = "cli.output.providerAccounts.removeDryRun"
	CLIOutputProviderAccountsProfilesBack     Key = "cli.output.providerAccounts.profilesWouldReturn"
	CLIOutputProviderAccountsRemoveHint       Key = "cli.output.providerAccounts.removeHint"
	CLIOutputProviderAccountsRemoved          Key = "cli.output.providerAccounts.removed"
	CLIOutputProviderAccountsProfilesReturned Key = "cli.output.providerAccounts.profilesReturned"
	CLIOutputDoctorTitle                      Key = "cli.output.doctor.title"
	CLIOutputDoctorResult                     Key = "cli.output.doctor.result"
	CLIOutputDoctorPass                       Key = "cli.output.doctor.pass"
	CLIOutputDoctorFail                       Key = "cli.output.doctor.fail"
	CLIOutputContextTitle                     Key = "cli.output.context.title"
	CLIOutputContextLineFolder                Key = "cli.output.context.lineFolder"
	CLIOutputContextLineProvider              Key = "cli.output.context.lineProvider"
	CLIOutputContextLineModel                 Key = "cli.output.context.lineModel"
	CLIOutputContextLineAPIModel              Key = "cli.output.context.lineAPIModel"
	CLIOutputContextLineUsage                 Key = "cli.output.context.lineUsage"
	CLIOutputContextLineUsageUnknown          Key = "cli.output.context.lineUsageUnknown"
	CLIOutputContextLineGuidelines            Key = "cli.output.context.lineGuidelines"
	CLIOutputContextCategoriesTitle           Key = "cli.output.context.categoriesTitle"
	CLIOutputContextCategoryLine              Key = "cli.output.context.categoryLine"
	CLIOutputContextCategoryTokensOnly        Key = "cli.output.context.categoryTokensOnly"
	CLIOutputContextToolsOne                  Key = "cli.output.context.toolsOne"
	CLIOutputContextToolsOther                Key = "cli.output.context.toolsOther"
	CLIOutputContextAvailableOne              Key = "cli.output.context.availableOne"
	CLIOutputContextAvailableOther            Key = "cli.output.context.availableOther"
	CLIOutputContextDeferredOne               Key = "cli.output.context.deferredOne"
	CLIOutputContextDeferredOther             Key = "cli.output.context.deferredOther"
	CLIOutputContextCatSystemPrompt           Key = "cli.output.context.catSystemPrompt"
	CLIOutputContextCatGuidelines             Key = "cli.output.context.catGuidelines"
	CLIOutputContextCatWorkspaceMap           Key = "cli.output.context.catWorkspaceMap"
	CLIOutputContextCatWorkspaceMapError      Key = "cli.output.context.catWorkspaceMapError"
	CLIOutputContextCatTools                  Key = "cli.output.context.catTools"
	CLIOutputContextCatFree                   Key = "cli.output.context.catFree"
)

func init() {
	for key, text := range map[Key]string{
		CLIOutputSessionsRewindDone:               "Sessão %[1]s voltou para a sequência %[2]d: arquivos restaurados: %[3]d, excluídos: %[4]d, ignorados: %[5]d.\n",
		CLIOutputSessionsRewindTitle:              "Plano de retorno da sessão QG",
		CLIOutputSessionsLineSession:              "sessão: %s",
		CLIOutputSessionsLineTarget:               "alvo: %s",
		CLIOutputSessionsLineKept:                 "mantidos: %d",
		CLIOutputSessionsLineDropped:              "descartados: %d",
		CLIOutputSessionsCompactTitle:             "Plano de compactação da sessão QG",
		CLIOutputSessionsLineCompactable:          "compactáveis: %d",
		CLIOutputSessionsLinePreserved:            "preservados: %d",
		CLIOutputSessionsLinePromptChars:          "caracteres da mensagem: %d",
		CLIOutputSessionsLineTruncatedYes:         "truncado: sim",
		CLIOutputSessionsLineTruncatedNo:          "truncado: não",
		CLIOutputSessionsNoneFound:                "Nenhuma sessão QG encontrada.",
		CLIOutputSessionsListTitle:                "Sessões QG (%d):",
		CLIOutputSessionsTreeTitle:                "Árvore da sessão QG:",
		CLIOutputSessionsRmDeleted:                "Sessão %s excluída.\n",
		CLIOutputSessionsPruneDone:                "Limpeza concluída: %d sessões removidas, %d mantidas, %d bloqueadas.\n",
		CLIOutputSessionsPruneDryRun:              "Simulação: %d sessões seriam removidas, %d mantidas, %d bloqueadas.\n",
		CLIOutputSessionsPruneSkipped:             "Sessões bloqueadas ignoradas: %s\n",
		CLIOutputUsageGateway:                     "Uso de tokens (gateway)\nJanela:  %[1]s → %[2]s\nEscopo:  %[3]s\nPedidos: %[4]s\nEntrada: %[5]s (inclui cache: %[6]s)\nSaída:   %[7]s\nTotal:   %[8]s\n",
		CLIOutputUsageReportTitle:                 "Relatório de uso (custo é uma estimativa reconstruída)\n\n",
		CLIOutputUsageHeaderDate:                  "data",
		CLIOutputUsageHeaderRequests:              "requisições",
		CLIOutputUsageHeaderTokens:                "tokens",
		CLIOutputUsageHeaderCost:                  "custo est.",
		CLIOutputUsageNetLOC:                      "\nLOC líquidas (estimativa): +%[1]d / -%[2]d = %[3]d\n",
		CLIOutputUsageTokensPerNetLOC:             "tokens por LOC líquidas: %.1f\n",
		CLIOutputUsageCostPerNetLOC:               "custo est. por LOC líquidas: %s\n",
		CLIOutputUsageTokensPerNetLOCNA:           "tokens por LOC líquidas: n/d (LOC líquidas <= 0)\n",
		CLIOutputUsageCostPerNetLOCNA:             "custo est. por LOC líquidas: n/d (LOC líquidas <= 0)\n",
		CLIOutputLineRoot:                         "raiz: %s",
		CLIOutputLineName:                         "nome: %s",
		CLIOutputLinePath:                         "  caminho: %s",
		CLIOutputLineSource:                       "  origem: %s",
		CLIOutputLineHash:                         "  hash: %s",
		CLIOutputLineManifest:                     "  manifesto: %s",
		CLIOutputLineError:                        "erro: %s",
		CLIOutputStateEnabled:                     "ativado",
		CLIOutputStateDisabled:                    "desativado",
		CLIOutputHashDriftYes:                     "  hash divergente: sim",
		CLIOutputHashDriftNo:                      "  hash divergente: não",
		CLIOutputWorkflowsWorktreeTitle:           "Worktree QG pronta",
		CLIOutputWorkflowsLineReused:              "reutilizada: sim",
		CLIOutputWorkflowsLinePath:                "caminho: %s",
		CLIOutputWorkflowsLineRepo:                "repositório: %s",
		CLIOutputWorkflowsReleased:                "worktree liberada: %s\n",
		CLIOutputWorktreeExitNotice:               "Worktree: %s",
		CLIOutputWorkflowsVerifyTitle:             "Verificação QG",
		CLIOutputWorkflowsVerifySummary:           "resumo: total: %[1]d, aprovados: %[2]d, reprovados: %[3]d, com erro: %[4]d",
		CLIOutputWorkflowsVerifyNone:              "  (nenhuma verificação encontrada)",
		CLIOutputWorkflowsVerifyStatusPass:        "aprovado",
		CLIOutputWorkflowsVerifyStatusFail:        "reprovado",
		CLIOutputWorkflowsVerifyStatusError:       "erro",
		CLIOutputWorkflowsVerifyFailure:           "    falha: %s",
		CLIOutputWorkflowsVerifyFailureIn:         "    falha: %[1]s em %[2]s",
		CLIOutputWorkflowsVerifyErrorLine:         "    erro: %s",
		CLIOutputWorkflowsTestsLine:               "    testes: total: %d, aprovados: %d, reprovados: %d",
		CLIOutputWorkflowsTestsLineSkipped:        "    testes: total: %d, aprovados: %d, reprovados: %d, %d ignorados",
		CLIOutputWorkflowsLoopTitle:               "Autoverificação QG",
		CLIOutputWorkflowsLoopAttempts:            "tentativas: %d",
		CLIOutputWorkflowsLoopStop:                "parada: %s",
		CLIOutputWorkflowsLoopAttemptPass:         "  tentativa %d: passou",
		CLIOutputWorkflowsLoopAttemptFail:         "  tentativa %d: falhou",
		CLIOutputWorkflowsLoopErrorLine:           "erro: %s",
		CLIOutputWorkflowsRemediationLine:         "    correção: %s",
		CLIOutputWorkflowsRemediationApplied:      "aplicada",
		CLIOutputWorkflowsRemediationNot:          "não aplicada",
		CLIOutputWorkflowsRemediationWith:         "aplicada - %s",
		CLIOutputWorkflowsRemediationNotWith:      "não aplicada - %s",
		CLIOutputWorkflowsChangesTitle:            "Alterações QG",
		CLIOutputWorkflowsFilesChanged:            "arquivos: %d alterados",
		CLIOutputWorkflowsCleanLine:               "limpo: true",
		CLIOutputWorkflowsCommitTitle:             "Commit de alterações QG",
		CLIOutputWorkflowsLineMessage:             "mensagem: %s",
		CLIOutputWorkflowsCommittedLine:           "efetivado: %t",
		CLIOutputWorkflowsGeneratingCommit:        "Gerando mensagem de commit...",
		CLIOutputWorkflowsBranchPushed:            "Branch %[1]s enviada para %[2]s\n",
		CLIOutputWorkflowsBranchPushedDry:         "Branch %[1]s enviada para %[2]s (simulação)\n",
		CLIOutputWorkflowsBranchCreated:           "Branch %[1]s criada (estava em %[2]s)\n",
		CLIOutputWorkflowsGeneratingBranch:        "Gerando nome de branch...",
		CLIOutputWorkflowsSendingUpstream:         "Enviando a branch atual para definir o upstream...",
		CLIOutputWorkflowsEmptyCommitMessage:      "o provedor retornou uma mensagem de commit vazia",
		CLIOutputBackendsMCPServers:               "  Servidores MCP: %d",
		CLIOutputBackendsDoctorTitle:              "Diagnóstico de backends QG",
		CLIOutputBackendsDoctorOverall:            "Geral: %s",
		CLIOutputBackendsDoctorAction:             "  ação: %s",
		CLIOutputBackendsStatusPass:               "aprovado",
		CLIOutputBackendsStatusWarn:               "aviso",
		CLIOutputBackendsStatusFail:               "reprovado",
		CLIOutputDistributionSkillUpdated:         "Skill %q atualizada.",
		CLIOutputDistributionSkillInstalled:       "Skill %q instalada.",
		CLIOutputDistributionSkillRemoved:         "Skill %q removida.\n",
		CLIOutputDistributionPluginUpdated:        "Plugin %s@%s atualizado.",
		CLIOutputDistributionPluginInstalled:      "Plugin %s@%s instalado.",
		CLIOutputDistributionPluginActivation:     "A ativação passa pelo fluxo normal de permissão; nenhum script de instalação foi executado.",
		CLIOutputDistributionPluginRemoved:        "Plugin %q removido.\n",
		CLIOutputDistributionStateEnabled:         "  estado: ativado",
		CLIOutputDistributionStateDisabled:        "  estado: desativado",
		CLIOutputDistributionLineTools:            "  ferramentas: %d",
		CLIOutputDistributionLineLockSource:       "  origem do lock: %s",
		CLIOutputDistributionLineLockHash:         "  hash do lock: %s",
		CLIOutputDistributionLineEntry:            "  entrada:   %s",
		CLIOutputDistributionToolCreated:          "Ferramenta %q criada em %s.",
		CLIOutputDistributionNextStepsTitle:       "Próximos passos:",
		CLIOutputDistributionNextStep1:            "  1. Implemente o TODO no script de entrada.",
		CLIOutputDistributionNextStep2:            "  2. Rode `qg tools list` para confirmar o carregamento.",
		CLIOutputDistributionNextStep3:            "  3. A ferramenta é ativada pelo fluxo normal de permissão.",
		CLIOutputDistributionToolboxNone:          "Nenhuma ferramenta de plugin QG encontrada em %s.",
		CLIOutputDistributionToolboxTitle:         "Ferramentas QG:",
		CLIOutputDistributionToolboxDiag:          "Diagnóstico de ferramentas:",
		CLIOutputRepoInfoLabelFiles:               "Arquivos",
		CLIOutputRepoInfoLabelDirs:                "Pastas",
		CLIOutputRepoInfoLabelLOC:                 "LOC estimadas",
		CLIOutputRepoInfoLabelLanguage:            "Linguagem principal",
		CLIOutputRepoInfoLabelRemote:              "Remoto",
		CLIOutputRepoInfoLabelAge:                 "Idade",
		CLIOutputRepoInfoLabelContributors:        "Contribuidores",
		CLIOutputRepoInfoLabelPace:                "Ritmo",
		CLIOutputRepoInfoLabelBuild:               "Ferramentas de build",
		CLIOutputRepoInfoLabelTest:                "Ferramentas de teste",
		CLIOutputRepoInfoDirsValue:                "%d (profundidade máx. %d)",
		CLIOutputRepoInfoLanguagesTitle:           "Linguagens:\n",
		CLIOutputRepoInfoMoreLanguages:            "  +%d outras\n",
		CLIOutputRepoInfoFileOne:                  "1 arquivo",
		CLIOutputRepoInfoFileOther:                "%d arquivos",
		CLIOutputRepoInfoAgeOne:                   "1 dia",
		CLIOutputRepoInfoAgeOther:                 "%d dias",
		CLIOutputRepoInfoPackageOne:               " (1 pacote)",
		CLIOutputRepoInfoPackageOther:             " (%d pacotes)",
		CLIOutputRepoInfoWorkspaceNone:            "nenhum",
		CLIOutputRepoInfoContributorsValue:        "%d (últimos 90d)",
		CLIOutputRepoInfoVelocityValue:            "%s (últimos 30d)",
		CLIOutputProviderAdded:                    "Provedor %s adicionado a %s\n",
		CLIOutputProviderCheckReport:              "Verificação do provedor\nnome: %s\nestado: %s\ntipo: %s\nmodelo: %s\nmodelo da API: %s\n",
		CLIOutputProviderConnectivityLine:         "conectividade: %s\n",
		CLIOutputProviderNextLine:                 "próximo: %s\n",
		CLIOutputProviderModelsTitle:              "Modelos do provedor (%s)\n",
		CLIOutputProviderModelsFound:              "Modelos encontrados: %d\n",
		CLIOutputProviderNextExec:                 "próximo: qg exec %q --model %s\n",
		CLIOutputProviderSetupPlanTitle:           "Plano de configuração do provedor",
		CLIOutputProviderSetupPlanEnv:             "Defina %s com sua chave de API antes de rodar as verificações de conectividade.",
		CLIOutputProviderSetupPlanCommands:        "Próximos comandos:",
		CLIOutputProviderActiveLine:               "Provedor ativo: %s\n",
		CLIOutputProviderRemoved:                  "Provedor %s removido\n",
		CLIOutputProviderKeyDeleted:               "Chave de API guardada apagada.",
		CLIOutputProviderOAuthDeleted:             "Login OAuth apagado.",
		CLIOutputProviderRenamed:                  "Provedor %s renomeado para %s\n",
		CLIOutputProviderOAuthMoved:               "Login OAuth movido para o novo nome.",
		CLIOutputProviderUnpersistedUse:           "O provedor %q não está salvo no config.json (provavelmente definido por variável de ambiente), então não há perfil salvo para ativar.\nEle fica disponível enquanto a variável de ambiente estiver definida, mas só vale quando selecionado (por exemplo via QG_PROVIDER); remova a variável de ambiente para o QG parar de detectá-lo.",
		CLIOutputProviderUnpersistedRemove:        "O provedor %q não está salvo no config.json (provavelmente definido por variável de ambiente) — não há nada para remover.\nRemova a variável de ambiente para o QG parar de detectá-lo.",
		CLIOutputProviderUnpersistedRename:        "O provedor %q não está salvo no config.json (provavelmente definido por variável de ambiente), então não há perfil salvo para renomear.",
		CLIOutputProviderDetectTitle:              "Runtimes locais detectados:",
		CLIOutputProviderDetectNoneRunning:        "  (nenhum em execução nas portas padrão)",
		CLIOutputProviderDetectModelsLine:         "    modelos: %s",
		CLIOutputProviderDetectProviders:          "Provedores configurados:",
		CLIOutputProviderDetectNoneConfigured:     "  (nenhum configurado — rode `qg setup`)",
		CLIOutputProviderDetectUnnamed:            "(sem nome)",
		CLIOutputProviderDetectActive:             " (ativo)",
		CLIOutputProviderDetectReady:              "    (pronto)",
		CLIOutputAccountBalance:                   "Saldo disponível: %s\nSaldo padrão:     %s\nBônus:            %s\nMoeda:            %s\n",
		CLIOutputAccountKeyInfo:                   "Nome:             %s\nPrefixo:          %s\nID:               %s\nCriada em:        %s\nPlano:            %s (%s)\nModelos permitidos: %s\n",
		CLIOutputAccountModelsAll:                 "todos",
		CLIOutputCommandCenterMethodOAuth:         "conta (OAuth)",
		CLIOutputCommandCenterMethodAgent:         "conta",
		CLIOutputCommandCenterMethodAPIKey:        "chave de API",
		CLIOutputCommandCenterStateConnected:      "conectado",
		CLIOutputCommandCenterStateInstalled:      "instalado (sessão não verificada)",
		CLIOutputCommandCenterStateExpired:        "expirado",
		CLIOutputCommandCenterStateMissing:        "desconectado",
		CLIOutputCommandCenterStateBinding:        "erro de vínculo",
		CLIOutputCommandCenterStateLine:           "estado: %s",
		CLIOutputCommandCenterStateSegment:        " | estado: %s",
		CLIOutputCommandCenterPricingLine:         "in %s/%s out %s por 1M",
		CLIOutputCommandCenterAcceptsBonus:        "aceita bônus",
		CLIOutputCommandCenterOffer:               "oferta %s",
		CLIOutputCommandCenterOfferDiscount:       "oferta %[1]s -%[2]d%%",
		CLIOutputCommandCenterCapabilities:        "recursos: %s",
		CLIOutputTrustAdded:                       "Pasta de trabalho confiável: %s\n",
		CLIOutputTrustNone:                        "Nenhuma pasta de trabalho confiável.",
		CLIOutputTrustRemoved:                     "Pasta de trabalho removida da lista de confiáveis: %s\n",
		CLIOutputCronCreated:                      "Tarefa de cron %s (%s) criada; próxima execução %s.\n",
		CLIOutputCronNone:                         "Nenhuma tarefa agendada.",
		CLIOutputCronListLine:                     "%s · %s · %s (próxima: %s) · #%d · %s\n",
		CLIOutputCronStatusActive:                 "ativa",
		CLIOutputCronStatusPaused:                 "pausada",
		CLIOutputCronRemovedLine:                  "Tarefa de cron %s removida.\n",
		CLIOutputCronPausedLine:                   "Tarefa de cron %s pausada.\n",
		CLIOutputCronResumed:                      "Tarefa de cron %s retomada (próxima execução %s).\n",
		CLIOutputCronStopped:                      "Agendador de cron parado.",
		CLIOutputCronRanRemoved:                   "executou %s -> saída %d (tarefa removida durante a execução)\n",
		CLIOutputCronRanNext:                      "executou %s -> saída %d (próxima: %s)\n",
		CLIOutputDaemonAlreadyRunning:             "o qg daemon já está em execução",
		CLIOutputDaemonStarted:                    "qg daemon iniciado (socket %s)\n",
		CLIOutputDaemonNotRunning:                 "o qg daemon não está em execução",
		CLIOutputDaemonStopped:                    "qg daemon parado",
		CLIOutputDaemonStatusLine:                 "daemon pid=%d versão=%d socket=%s\n",
		CLIOutputDaemonPoolLine:                   "pool tamanho=%d ocupados=%d fila=%d\n",
		CLIOutputDaemonSessionLine:                "  sessão %s estado=%s linhas=%d\n",
		CLIOutputDaemonRemoteBridge:               "ponte remota do qg daemon escutando em %s (TLS)\n",
		CLIOutputDaemonLinkShow:                   "link %s -> %s em %s\n",
		CLIOutputDaemonLinkSent:                   "%s enviado; repo remoto em %s\n",
		CLIOutputDaemonLinkRunHint:                "rode com: qg daemon run --remote %s --cwd %s ...\n",
		CLIOutputDaemonLinkSaved:                  "link de sessão salvo em %s\n",
		CLIOutputRolesSetDone:                     "Role %q configurada para usar o modelo %q.\n",
		CLIOutputRolesUnsetDone:                   "Role %q removida (voltará a usar o modelo ativo da sessão).\n",
		CLIOutputRolesDefaultStatus:               "(padrão da sessão)",
		CLIOutputRolesTaskDescription:             "Modelo dedicado para delegação de tasks e subagentes (Task e swarm).",
		CLIOutputRolesPlanDescription:             "Modelo dedicado para planejamento (qg exec --plan / /plan).",
		CLIOutputRolesCompactionDescription:       "Modelo dedicado para sumários de compactação de contexto.",
		CLIOutputRolesSpecDescription:             "Modelo dedicado para rascunho de specs (qg exec --use-spec / /spec).",
		CLIOutputRolesBTWDescription:              "Modelo dedicado para conversas paralelas /btw.",
		CLIOutputRolesFastDescription:             "Modelo leve para tarefas auxiliares (ex.: título automático da sessão).",
		CLIOutputSpecialistCreated:                "Especialista %s criado em %s\n",
		CLIOutputSpecialistDeleted:                "Especialista %s removido de %s\n",
		CLIOutputSpecialistEdited:                 "Especialista %s editado em %s\n",
		CLIOutputSpecialistListTitle:              "Especialistas do QG:",
		CLIOutputSpecialistListWarning:            "  aviso: %s",
		CLIOutputSpecialistListNone:               "  (nenhum)",
		CLIOutputSpecialistListTools:              "    ferramentas: %s",
		CLIOutputSpecialistListWarnings:           "    avisos: %s",
		CLIOutputSpecialistToolsDefault:           "%s (padrão)",
		CLIOutputHooksSaved:                       "Hook %s [%s] salvo em %s.\n",
		CLIOutputHooksRemoved:                     "Hook %s removido de %s.\n",
		CLIOutputHooksNoneConfigured:              "Nenhum hook chamado %s configurado em %s.\n",
		CLIOutputHooksEnabledNow:                  "Hook %s agora está ativado em %s.\n",
		CLIOutputHooksDisabledNow:                 "Hook %s agora está desativado em %s.\n",
		CLIOutputHooksListTitleEnabled:            "Hooks do QG: ativado",
		CLIOutputHooksListTitleDisabled:           "Hooks do QG: desativado",
		CLIOutputHooksListNone:                    "  Nenhum hook configurado.",
		CLIOutputHooksListDiagnostics:             "Diagnóstico de hooks:",
		CLIOutputPluginsListNone:                  "Nenhum plugin local do QG carregado.",
		CLIOutputPluginsListTitle:                 "Plugins do QG:",
		CLIOutputPluginsCountToolOne:              "%d ferramenta",
		CLIOutputPluginsCountToolOther:            "%d ferramentas",
		CLIOutputPluginsCountPromptOne:            "%d prompt",
		CLIOutputPluginsCountPromptOther:          "%d prompts",
		CLIOutputPluginsCountSkillOne:             "%d skill",
		CLIOutputPluginsCountSkillOther:           "%d skills",
		CLIOutputPluginsCountHookOne:              "%d hook",
		CLIOutputPluginsCountHookOther:            "%d hooks",
		CLIOutputPluginsMetaAuthor:                "autor: %s",
		CLIOutputPluginsMetaLicense:               "licença: %s",
		CLIOutputPluginsMetaKeywords:              "palavras-chave: %s",
		CLIOutputPluginsListDiagnostics:           "Diagnóstico de plugins:",
		CLIOutputMCPServerAdded:                   "Servidor MCP %s adicionado em %s.\n",
		CLIOutputMCPServerUpdated:                 "Servidor MCP %s atualizado em %s.\n",
		CLIOutputMCPServerRemoved:                 "Servidor MCP %s removido de %s.\n",
		CLIOutputMCPServerNoneConfigured:          "Nenhum servidor MCP chamado %s configurado em %s.\n",
		CLIOutputMCPServerNowEnabled:              "Servidor MCP %s agora está ativado em %s.\n",
		CLIOutputMCPServerNowDisabled:             "Servidor MCP %s agora está desativado em %s.\n",
		CLIOutputMCPServerAlreadyEnabled:          "Servidor MCP %s já estava ativado em %s.\n",
		CLIOutputMCPServerAlreadyDisabled:         "Servidor MCP %s já estava desativado em %s.\n",
		CLIOutputMCPServerUnreachableDetail:       "Servidor MCP %s não está acessível: %s",
		CLIOutputMCPServerAccessible:              "Servidor MCP %s acessível. Ferramentas disponíveis: %d.\n",
		CLIOutputMCPServerNotProject:              "Servidor MCP %s não é de projeto: dispensa aprovação.\n",
		CLIOutputMCPServerApproved:                "Servidor MCP %s aprovado para o projeto %s.\n",
		CLIOutputMCPApproveCmdLine:                "  comando: %s",
		CLIOutputMCPApproveToolsAllowed:           "  ferramentas permitidas: %s",
		CLIOutputMCPApproveToolsBlocked:           "  ferramentas bloqueadas: %s",
		CLIOutputMCPToolsNone:                     "Nenhuma ferramenta MCP configurada.",
		CLIOutputMCPToolsTitle:                    "Ferramentas MCP:",
		CLIOutputMCPServersNone:                   "Nenhum servidor MCP configurado.",
		CLIOutputMCPServersTitle:                  "Servidores MCP:",
		CLIOutputMCPServersUnverified:             " · ? não verificado (projeto não confiável)",
		CLIOutputMCPServersPending:                " · ? aguarda aprovação (qg mcp approve %s)",
		CLIOutputMCPPermsRevokedTool:              "Permissões revogadas: %d (ferramenta MCP %s/%s).\n",
		CLIOutputMCPPermsRevokedServer:            "Permissões revogadas: %d (servidor MCP %s).\n",
		CLIOutputMCPPermsCleared:                  "Permissões MCP apagadas: %d.\n",
		CLIOutputFFmpegVersionUnknown:             "(versão desconhecida)",
		CLIOutputFFmpegDownloading:                "Baixando ffmpeg %s (download único, ~115–170 MB conforme a plataforma)...\n",
		CLIOutputFFmpegReady:                      "ffmpeg pronto em %s\nffprobe em %s\n",
		CLIOutputLoginAPIKeySaved:                 "Chave de API validada e salva.\nProvedor %s agora ativo (config: %s).\n",
		CLIOutputLoginOAuthDone:                   "Login OAuth concluído e token validado.\nProvedor %s agora ativo (config: %s).\n",
		CLIOutputLoginKeyPromptQG:                 "Chave de API do Quebra Galho: ",
		CLIOutputLoginKeyPromptFor:                "Chave de API de %s: ",
		CLIOutputProviderConnectAPIKeySaved:       "Chave de API validada e guardada no cofre de credenciais.\n%s\n",
		CLIOutputProviderConnectAgentDone:         "Cliente oficial verificado. O login continua com ele; o qg não guarda credencial.\n%s\nO cliente roda as próprias ferramentas na pasta do projeto, fora do isolamento do qg. O que ele pede para aprovar segue o seu modo de permissão, e o qg oferece a ele a ferramenta de subagentes.\n",
		CLIOutputProviderDisconnectAgent:          "Perfil %s removido. O login do cliente oficial não foi tocado; para sair da conta, use o próprio cliente.\n",
		CLIOutputProviderDisconnectAPIKey:         "Desconectado de %s: login e chave apagados. O perfil continua salvo; conecte de novo com `%s`.\n",
		CLIOutputProviderConnectLineActive:        "Provedor %s conectado (%s, modelo %s) e agora ativo.",
		CLIOutputProviderConnectLineInactive:      "Provedor %s conectado (%s, modelo %s).",
		CLIOutputProviderConnectMethodAPIKey:      "chave de API",
		CLIOutputProviderConnectMethodOAuth:       "conta",
		CLIOutputProviderConnectMethodAgent:       "cliente oficial",
		CLIOutputAuthLogoutNone:                   "Nenhuma credencial guardada para %s.\n",
		CLIOutputAuthLogoutDone:                   "Desconectado de %s.\n",
		CLIOutputAuthTokenRenewed:                 "Token OAuth de %s renovado.\n",
		CLIOutputAuthWatching:                     "Monitorando %s — o token é renovado antes de expirar. Pressione Ctrl+C para parar.\n",
		CLIOutputAuthResetDone:                    "Tokens OAuth guardados foram apagados.",
		CLIOutputMCPOAuthSaved:                    "Credenciais OAuth de %s guardadas.\n",
		CLIOutputMCPOAuthRemoved:                  "Credenciais OAuth de %s removidas.\n",
		CLIOutputMCPOAuthNoneStored:               "Nenhuma credencial OAuth guardada para %s.\n",
		CLIOutputSkillsListNone:                   "Nenhuma skill encontrada.",
		CLIOutputProviderAccountsNone:             "  (nenhuma conta)",
		CLIOutputProviderAccountsConnected:        "conectada",
		CLIOutputProviderAccountsDisconnected:     "desconectada",
		CLIOutputProviderAccountsInUse:            " [em uso]",
		CLIOutputProviderAccountsCreated:          "Conta %s (%s) criada para %s em %s\n",
		CLIOutputProviderAccountsLoginSkip:        "Login pulado. Para entrar depois: `qg providers accounts login %s %s`\n",
		CLIOutputProviderAccountsLoginState:       "Conta %s (%s) de %s: %s",
		CLIOutputProviderAccountsUseSystem:        "%s agora usa a conta sistema (login padrão) nos perfis: %s\n",
		CLIOutputProviderAccountsUse:              "%s agora usa a conta %s (%s) nos perfis: %s\n",
		CLIOutputProviderAccountsRenamed:          "Conta %s (%s) de %s renomeada para %s\n",
		CLIOutputProviderAccountsRemoveDry:        "Nada foi removido. Seria apagada a pasta da conta %s (%s) de %s: %s\n",
		CLIOutputProviderAccountsProfilesBack:     "Os perfis %s voltariam para a conta sistema.\n",
		CLIOutputProviderAccountsRemoveHint:       "Para remover de verdade, rode: `qg providers accounts remove %s %s --yes`\n",
		CLIOutputProviderAccountsRemoved:          "Conta %s (%s) de %s removida: %s\n",
		CLIOutputProviderAccountsProfilesReturned: "Os perfis %s voltaram para a conta sistema.\n",
		CLIOutputDoctorTitle:                      "Relatório do qg doctor (%s)",
		CLIOutputDoctorResult:                     "Resultado: %s",
		CLIOutputDoctorPass:                       "ok",
		CLIOutputDoctorFail:                       "com falhas",
		CLIOutputContextTitle:                     "Relatório de contexto do QG",
		CLIOutputContextLineFolder:                "pasta: %s",
		CLIOutputContextLineProvider:              "provedor: %s",
		CLIOutputContextLineModel:                 "modelo: %s",
		CLIOutputContextLineAPIModel:              "modelo da API: %s",
		CLIOutputContextLineUsage:                 "uso: %s/%s tokens (%.1f%%)",
		CLIOutputContextLineUsageUnknown:          "uso: %s tokens (janela de contexto desconhecida)",
		CLIOutputContextLineGuidelines:            "diretrizes do projeto: %s",
		CLIOutputContextCategoriesTitle:           "Categorias:",
		CLIOutputContextCategoryLine:              "  %s: %s tokens (%.1f%%)",
		CLIOutputContextCategoryTokensOnly:        "  %s: %s tokens",
		CLIOutputContextToolsOne:                  "ferramenta: %d exposta",
		CLIOutputContextToolsOther:                "ferramentas: %d expostas",
		CLIOutputContextAvailableOne:              "disponível",
		CLIOutputContextAvailableOther:            "disponíveis",
		CLIOutputContextDeferredOne:               "adiada",
		CLIOutputContextDeferredOther:             "adiadas",
		CLIOutputContextCatSystemPrompt:           "Prompt do sistema",
		CLIOutputContextCatGuidelines:             "Diretrizes do projeto",
		CLIOutputContextCatWorkspaceMap:           "Mapa da pasta de trabalho",
		CLIOutputContextCatWorkspaceMapError:      "Mapa da pasta de trabalho (erro: %s)",
		CLIOutputContextCatTools:                  "Ferramentas",
		CLIOutputContextCatFree:                   "Livres",
	} {
		catalogs[PTBR][key] = text
	}
}

func init() {
	for key, text := range map[Key]string{
		CLIOutputSessionsRewindDone:               "Session %[1]s rewound to sequence %[2]d: %[3]d files restored, %[4]d deleted, %[5]d skipped.\n",
		CLIOutputSessionsRewindTitle:              "QG session rewind plan",
		CLIOutputSessionsLineSession:              "session: %s",
		CLIOutputSessionsLineTarget:               "target: %s",
		CLIOutputSessionsLineKept:                 "kept: %d",
		CLIOutputSessionsLineDropped:              "discarded: %d",
		CLIOutputSessionsCompactTitle:             "QG session compaction plan",
		CLIOutputSessionsLineCompactable:          "compactable: %d",
		CLIOutputSessionsLinePreserved:            "preserved: %d",
		CLIOutputSessionsLinePromptChars:          "message characters: %d",
		CLIOutputSessionsLineTruncatedYes:         "truncated: yes",
		CLIOutputSessionsLineTruncatedNo:          "truncated: no",
		CLIOutputSessionsNoneFound:                "No QG sessions found.",
		CLIOutputSessionsListTitle:                "QG sessions (%d):",
		CLIOutputSessionsTreeTitle:                "QG session tree:",
		CLIOutputSessionsRmDeleted:                "Session %s deleted.\n",
		CLIOutputSessionsPruneDone:                "Prune complete: %d sessions removed, %d kept, %d locked-skipped.\n",
		CLIOutputSessionsPruneDryRun:              "Dry run: %d sessions would be removed, %d kept, %d locked-skipped.\n",
		CLIOutputSessionsPruneSkipped:             "Locked sessions skipped: %s\n",
		CLIOutputUsageGateway:                     "Token usage (gateway)\nWindow:  %[1]s → %[2]s\nScope:   %[3]s\nRequests: %[4]s\nInput:   %[5]s (incl. cache: %[6]s)\nOutput:  %[7]s\nTotal:   %[8]s\n",
		CLIOutputUsageReportTitle:                 "Usage report (cost is a rebuilt estimate)\n\n",
		CLIOutputUsageHeaderDate:                  "date",
		CLIOutputUsageHeaderRequests:              "requests",
		CLIOutputUsageHeaderTokens:                "tokens",
		CLIOutputUsageHeaderCost:                  "est. cost",
		CLIOutputUsageNetLOC:                      "\nNet LOC (estimate): +%[1]d / -%[2]d = %[3]d\n",
		CLIOutputUsageTokensPerNetLOC:             "tokens per net LOC: %.1f\n",
		CLIOutputUsageCostPerNetLOC:               "est. cost per net LOC: %s\n",
		CLIOutputUsageTokensPerNetLOCNA:           "tokens per net LOC: n/a (net LOC <= 0)\n",
		CLIOutputUsageCostPerNetLOCNA:             "est. cost per net LOC: n/a (net LOC <= 0)\n",
		CLIOutputLineRoot:                         "root: %s",
		CLIOutputLineName:                         "name: %s",
		CLIOutputLinePath:                         "  path: %s",
		CLIOutputLineSource:                       "  source: %s",
		CLIOutputLineHash:                         "  hash: %s",
		CLIOutputLineManifest:                     "  manifest: %s",
		CLIOutputLineError:                        "error: %s",
		CLIOutputStateEnabled:                     "enabled",
		CLIOutputStateDisabled:                    "disabled",
		CLIOutputHashDriftYes:                     "  hash diverged: yes",
		CLIOutputHashDriftNo:                      "  hash diverged: no",
		CLIOutputWorkflowsWorktreeTitle:           "QG worktree ready",
		CLIOutputWorkflowsLineReused:              "reused: yes",
		CLIOutputWorkflowsLinePath:                "path: %s",
		CLIOutputWorkflowsLineRepo:                "repository: %s",
		CLIOutputWorkflowsReleased:                "worktree released: %s\n",
		CLIOutputWorktreeExitNotice:               "Worktree: %s",
		CLIOutputWorkflowsVerifyTitle:             "QG verification",
		CLIOutputWorkflowsVerifySummary:           "summary: total: %[1]d, passed: %[2]d, failed: %[3]d, with errors: %[4]d",
		CLIOutputWorkflowsVerifyNone:              "  (no checks found)",
		CLIOutputWorkflowsVerifyStatusPass:        "passed",
		CLIOutputWorkflowsVerifyStatusFail:        "failed",
		CLIOutputWorkflowsVerifyStatusError:       "error",
		CLIOutputWorkflowsVerifyFailure:           "    failure: %s",
		CLIOutputWorkflowsVerifyFailureIn:         "    failure: %[1]s in %[2]s",
		CLIOutputWorkflowsVerifyErrorLine:         "    error: %s",
		CLIOutputWorkflowsTestsLine:               "    tests: total: %d, passed: %d, failed: %d",
		CLIOutputWorkflowsTestsLineSkipped:        "    tests: total: %d, passed: %d, failed: %d, %d skipped",
		CLIOutputWorkflowsLoopTitle:               "QG self-verification",
		CLIOutputWorkflowsLoopAttempts:            "attempts: %d",
		CLIOutputWorkflowsLoopStop:                "stopped: %s",
		CLIOutputWorkflowsLoopAttemptPass:         "  attempt %d: passed",
		CLIOutputWorkflowsLoopAttemptFail:         "  attempt %d: failed",
		CLIOutputWorkflowsLoopErrorLine:           "error: %s",
		CLIOutputWorkflowsRemediationLine:         "    fix: %s",
		CLIOutputWorkflowsRemediationApplied:      "applied",
		CLIOutputWorkflowsRemediationNot:          "not applied",
		CLIOutputWorkflowsRemediationWith:         "applied - %s",
		CLIOutputWorkflowsRemediationNotWith:      "not applied - %s",
		CLIOutputWorkflowsChangesTitle:            "QG changes",
		CLIOutputWorkflowsFilesChanged:            "files: %d changed",
		CLIOutputWorkflowsCleanLine:               "clean: true",
		CLIOutputWorkflowsCommitTitle:             "QG commit changes",
		CLIOutputWorkflowsLineMessage:             "message: %s",
		CLIOutputWorkflowsCommittedLine:           "committed: %t",
		CLIOutputWorkflowsGeneratingCommit:        "Generating commit message...",
		CLIOutputWorkflowsBranchPushed:            "Branch %[1]s pushed to %[2]s\n",
		CLIOutputWorkflowsBranchPushedDry:         "Branch %[1]s pushed to %[2]s (dry run)\n",
		CLIOutputWorkflowsBranchCreated:           "Branch %[1]s created (was on %[2]s)\n",
		CLIOutputWorkflowsGeneratingBranch:        "Generating branch name...",
		CLIOutputWorkflowsSendingUpstream:         "Pushing the current branch to set its upstream...",
		CLIOutputWorkflowsEmptyCommitMessage:      "the provider returned an empty commit message",
		CLIOutputBackendsMCPServers:               "  MCP servers: %d",
		CLIOutputBackendsDoctorTitle:              "QG backend diagnostics",
		CLIOutputBackendsDoctorOverall:            "Overall: %s",
		CLIOutputBackendsDoctorAction:             "  action: %s",
		CLIOutputBackendsStatusPass:               "passed",
		CLIOutputBackendsStatusWarn:               "warning",
		CLIOutputBackendsStatusFail:               "failed",
		CLIOutputDistributionSkillUpdated:         "Skill %q updated.",
		CLIOutputDistributionSkillInstalled:       "Skill %q installed.",
		CLIOutputDistributionSkillRemoved:         "Skill %q removed.\n",
		CLIOutputDistributionPluginUpdated:        "Plugin %s@%s updated.",
		CLIOutputDistributionPluginInstalled:      "Plugin %s@%s installed.",
		CLIOutputDistributionPluginActivation:     "Activation goes through the normal permission flow; no install script was run.",
		CLIOutputDistributionPluginRemoved:        "Plugin %q removed.\n",
		CLIOutputDistributionStateEnabled:         "  state: enabled",
		CLIOutputDistributionStateDisabled:        "  state: disabled",
		CLIOutputDistributionLineTools:            "  tools: %d",
		CLIOutputDistributionLineLockSource:       "  lock source: %s",
		CLIOutputDistributionLineLockHash:         "  lock hash: %s",
		CLIOutputDistributionLineEntry:            "  entry:   %s",
		CLIOutputDistributionToolCreated:          "Tool %q created in %s.",
		CLIOutputDistributionNextStepsTitle:       "Next steps:",
		CLIOutputDistributionNextStep1:            "  1. Implement the TODO in the entry script.",
		CLIOutputDistributionNextStep2:            "  2. Run `qg tools list` to confirm it loads.",
		CLIOutputDistributionNextStep3:            "  3. The tool is activated through the normal permission flow.",
		CLIOutputDistributionToolboxNone:          "No QG plugin tools found in %s.",
		CLIOutputDistributionToolboxTitle:         "QG tools:",
		CLIOutputDistributionToolboxDiag:          "Tool diagnostics:",
		CLIOutputRepoInfoLabelFiles:               "Files",
		CLIOutputRepoInfoLabelDirs:                "Directories",
		CLIOutputRepoInfoLabelLOC:                 "Estimated LOC",
		CLIOutputRepoInfoLabelLanguage:            "Primary language",
		CLIOutputRepoInfoLabelRemote:              "Remote",
		CLIOutputRepoInfoLabelAge:                 "Age",
		CLIOutputRepoInfoLabelContributors:        "Contributors",
		CLIOutputRepoInfoLabelPace:                "Pace",
		CLIOutputRepoInfoLabelBuild:               "Build tools",
		CLIOutputRepoInfoLabelTest:                "Test tools",
		CLIOutputRepoInfoDirsValue:                "%d (max depth %d)",
		CLIOutputRepoInfoLanguagesTitle:           "Languages:\n",
		CLIOutputRepoInfoMoreLanguages:            "  +%d more\n",
		CLIOutputRepoInfoFileOne:                  "1 file",
		CLIOutputRepoInfoFileOther:                "%d files",
		CLIOutputRepoInfoAgeOne:                   "1 day",
		CLIOutputRepoInfoAgeOther:                 "%d days",
		CLIOutputRepoInfoPackageOne:               " (1 package)",
		CLIOutputRepoInfoPackageOther:             " (%d packages)",
		CLIOutputRepoInfoWorkspaceNone:            "none",
		CLIOutputRepoInfoContributorsValue:        "%d (last 90d)",
		CLIOutputRepoInfoVelocityValue:            "%s (last 30d)",
		CLIOutputProviderAdded:                    "Provider %s added to %s\n",
		CLIOutputProviderCheckReport:              "Provider check\nname: %s\nstatus: %s\ntype: %s\nmodel: %s\nAPI model: %s\n",
		CLIOutputProviderConnectivityLine:         "connectivity: %s\n",
		CLIOutputProviderNextLine:                 "next: %s\n",
		CLIOutputProviderModelsTitle:              "Provider models (%s)\n",
		CLIOutputProviderModelsFound:              "Found %d models\n",
		CLIOutputProviderNextExec:                 "next: qg exec %q --model %s\n",
		CLIOutputProviderSetupPlanTitle:           "Provider setup plan",
		CLIOutputProviderSetupPlanEnv:             "Set %s to your API key before running the connectivity checks.",
		CLIOutputProviderSetupPlanCommands:        "Next commands:",
		CLIOutputProviderActiveLine:               "Active provider: %s\n",
		CLIOutputProviderRemoved:                  "Provider %s removed\n",
		CLIOutputProviderKeyDeleted:               "Stored API key deleted.",
		CLIOutputProviderOAuthDeleted:             "OAuth login deleted.",
		CLIOutputProviderRenamed:                  "Provider %s renamed to %s\n",
		CLIOutputProviderOAuthMoved:               "OAuth login moved to the new name.",
		CLIOutputProviderUnpersistedUse:           "Provider %q isn't saved in config.json (probably set by an environment variable), so there's no saved profile to activate.\nIt stays available while the environment variable is set, but only takes effect when selected (e.g. via QG_PROVIDER); remove the environment variable to stop QG from detecting it.",
		CLIOutputProviderUnpersistedRemove:        "Provider %q isn't saved in config.json (probably set by an environment variable) — there's nothing to remove.\nRemove the environment variable to stop QG from detecting it.",
		CLIOutputProviderUnpersistedRename:        "Provider %q isn't saved in config.json (probably set by an environment variable), so there's no saved profile to rename.",
		CLIOutputProviderDetectTitle:              "Detected local runtimes:",
		CLIOutputProviderDetectNoneRunning:        "  (none running on the default ports)",
		CLIOutputProviderDetectModelsLine:         "    models: %s",
		CLIOutputProviderDetectProviders:          "Configured providers:",
		CLIOutputProviderDetectNoneConfigured:     "  (none configured — run `qg setup`)",
		CLIOutputProviderDetectUnnamed:            "(unnamed)",
		CLIOutputProviderDetectActive:             " (active)",
		CLIOutputProviderDetectReady:              "    (ready)",
		CLIOutputAccountBalance:                   "Available:      %s\nDefault:        %s\nBonus:          %s\nCurrency:       %s\n",
		CLIOutputAccountKeyInfo:                   "Name:             %s\nPrefix:           %s\nID:               %s\nCreated:          %s\nPlan:             %s (%s)\nAllowed models:   %s\n",
		CLIOutputAccountModelsAll:                 "all",
		CLIOutputCommandCenterMethodOAuth:         "account (OAuth)",
		CLIOutputCommandCenterMethodAgent:         "account",
		CLIOutputCommandCenterMethodAPIKey:        "API key",
		CLIOutputCommandCenterStateConnected:      "connected",
		CLIOutputCommandCenterStateInstalled:      "installed (unverified session)",
		CLIOutputCommandCenterStateExpired:        "expired",
		CLIOutputCommandCenterStateMissing:        "disconnected",
		CLIOutputCommandCenterStateBinding:        "binding error",
		CLIOutputCommandCenterStateLine:           "state: %s",
		CLIOutputCommandCenterStateSegment:        " | state: %s",
		CLIOutputCommandCenterPricingLine:         "in %s/%s out %s per 1M",
		CLIOutputCommandCenterAcceptsBonus:        "accepts bonus",
		CLIOutputCommandCenterOffer:               "offer %s",
		CLIOutputCommandCenterOfferDiscount:       "offer %[1]s -%[2]d%%",
		CLIOutputCommandCenterCapabilities:        "capabilities: %s",
		CLIOutputTrustAdded:                       "Trusted workspace folder: %s\n",
		CLIOutputTrustNone:                        "No trusted workspace folders.",
		CLIOutputTrustRemoved:                     "Workspace folder removed from trusted folders: %s\n",
		CLIOutputCronCreated:                      "Cron job %s (%s) created; next run %s.\n",
		CLIOutputCronNone:                         "No scheduled jobs.",
		CLIOutputCronListLine:                     "%s · %s · %s (next: %s) · #%d · %s\n",
		CLIOutputCronStatusActive:                 "active",
		CLIOutputCronStatusPaused:                 "paused",
		CLIOutputCronRemovedLine:                  "Cron job %s removed.\n",
		CLIOutputCronPausedLine:                   "Cron job %s paused.\n",
		CLIOutputCronResumed:                      "Cron job %s resumed (next run %s).\n",
		CLIOutputCronStopped:                      "Cron scheduler stopped.",
		CLIOutputCronRanRemoved:                   "ran %s -> exit %d (job removed while running)\n",
		CLIOutputCronRanNext:                      "ran %s -> exit %d (next: %s)\n",
		CLIOutputDaemonAlreadyRunning:             "the qg daemon is already running",
		CLIOutputDaemonStarted:                    "qg daemon started (socket %s)\n",
		CLIOutputDaemonNotRunning:                 "the qg daemon isn't running",
		CLIOutputDaemonStopped:                    "qg daemon stopped",
		CLIOutputDaemonStatusLine:                 "daemon pid=%d version=%d socket=%s\n",
		CLIOutputDaemonPoolLine:                   "pool size=%d busy=%d queue=%d\n",
		CLIOutputDaemonSessionLine:                "  session %s state=%s lines=%d\n",
		CLIOutputDaemonRemoteBridge:               "qg daemon remote bridge listening on %s (TLS)\n",
		CLIOutputDaemonLinkShow:                   "link %s -> %s at %s\n",
		CLIOutputDaemonLinkSent:                   "%s sent; remote repo at %s\n",
		CLIOutputDaemonLinkRunHint:                "run with: qg daemon run --remote %s --cwd %s ...\n",
		CLIOutputDaemonLinkSaved:                  "session link saved to %s\n",
		CLIOutputRolesSetDone:                     "Role %q set to use model %q.\n",
		CLIOutputRolesUnsetDone:                   "Role %q removed (will use the session's active model again).\n",
		CLIOutputRolesDefaultStatus:               "(session default)",
		CLIOutputRolesTaskDescription:             "Dedicated model for delegating tasks and subagents (Task and swarm).",
		CLIOutputRolesPlanDescription:             "Dedicated model for planning (qg exec --plan / /plan).",
		CLIOutputRolesCompactionDescription:       "Dedicated model for context compaction summaries.",
		CLIOutputRolesSpecDescription:             "Dedicated model for spec drafting (qg exec --use-spec / /spec).",
		CLIOutputRolesBTWDescription:              "Dedicated model for /btw side conversations.",
		CLIOutputRolesFastDescription:             "Lightweight model for auxiliary tasks (e.g. automatic session titles).",
		CLIOutputSpecialistCreated:                "Specialist %s created in %s\n",
		CLIOutputSpecialistDeleted:                "Specialist %s removed from %s\n",
		CLIOutputSpecialistEdited:                 "Specialist %s edited in %s\n",
		CLIOutputSpecialistListTitle:              "QG specialists:",
		CLIOutputSpecialistListWarning:            "  warning: %s",
		CLIOutputSpecialistListNone:               "  (none)",
		CLIOutputSpecialistListTools:              "    tools: %s",
		CLIOutputSpecialistListWarnings:           "    warnings: %s",
		CLIOutputSpecialistToolsDefault:           "%s (default)",
		CLIOutputHooksSaved:                       "Hook %s [%s] saved to %s.\n",
		CLIOutputHooksRemoved:                     "Hook %s removed from %s.\n",
		CLIOutputHooksNoneConfigured:              "No hook named %s configured in %s.\n",
		CLIOutputHooksEnabledNow:                  "Hook %s is now enabled in %s.\n",
		CLIOutputHooksDisabledNow:                 "Hook %s is now disabled in %s.\n",
		CLIOutputHooksListTitleEnabled:            "QG hooks: enabled",
		CLIOutputHooksListTitleDisabled:           "QG hooks: disabled",
		CLIOutputHooksListNone:                    "  No hooks configured.",
		CLIOutputHooksListDiagnostics:             "Hook diagnostics:",
		CLIOutputPluginsListNone:                  "No local QG plugins loaded.",
		CLIOutputPluginsListTitle:                 "QG plugins:",
		CLIOutputPluginsCountToolOne:              "%d tool",
		CLIOutputPluginsCountToolOther:            "%d tools",
		CLIOutputPluginsCountPromptOne:            "%d prompt",
		CLIOutputPluginsCountPromptOther:          "%d prompts",
		CLIOutputPluginsCountSkillOne:             "%d skill",
		CLIOutputPluginsCountSkillOther:           "%d skills",
		CLIOutputPluginsCountHookOne:              "%d hook",
		CLIOutputPluginsCountHookOther:            "%d hooks",
		CLIOutputPluginsMetaAuthor:                "author: %s",
		CLIOutputPluginsMetaLicense:               "license: %s",
		CLIOutputPluginsMetaKeywords:              "keywords: %s",
		CLIOutputPluginsListDiagnostics:           "Plugin diagnostics:",
		CLIOutputMCPServerAdded:                   "MCP server %s added to %s.\n",
		CLIOutputMCPServerUpdated:                 "MCP server %s updated in %s.\n",
		CLIOutputMCPServerRemoved:                 "MCP server %s removed from %s.\n",
		CLIOutputMCPServerNoneConfigured:          "No MCP server named %s configured in %s.\n",
		CLIOutputMCPServerNowEnabled:              "MCP server %s is now enabled in %s.\n",
		CLIOutputMCPServerNowDisabled:             "MCP server %s is now disabled in %s.\n",
		CLIOutputMCPServerAlreadyEnabled:          "MCP server %s was already enabled in %s.\n",
		CLIOutputMCPServerAlreadyDisabled:         "MCP server %s was already disabled in %s.\n",
		CLIOutputMCPServerUnreachableDetail:       "MCP server %s is not reachable: %s",
		CLIOutputMCPServerAccessible:              "MCP server %s reachable. %d tools available.\n",
		CLIOutputMCPServerNotProject:              "MCP server %s isn't a project server: no approval needed.\n",
		CLIOutputMCPServerApproved:                "MCP server %s approved for project %s.\n",
		CLIOutputMCPApproveCmdLine:                "  command: %s",
		CLIOutputMCPApproveToolsAllowed:           "  allowed tools: %s",
		CLIOutputMCPApproveToolsBlocked:           "  blocked tools: %s",
		CLIOutputMCPToolsNone:                     "No MCP tools configured.",
		CLIOutputMCPToolsTitle:                    "MCP tools:",
		CLIOutputMCPServersNone:                   "No MCP servers configured.",
		CLIOutputMCPServersTitle:                  "MCP servers:",
		CLIOutputMCPServersUnverified:             " · ? unverified (untrusted project)",
		CLIOutputMCPServersPending:                " · ? awaiting approval (qg mcp approve %s)",
		CLIOutputMCPPermsRevokedTool:              "Revoked %d permissions (MCP tool %s/%s).\n",
		CLIOutputMCPPermsRevokedServer:            "Revoked %d permissions (MCP server %s).\n",
		CLIOutputMCPPermsCleared:                  "Cleared %d MCP permissions.\n",
		CLIOutputFFmpegVersionUnknown:             "(unknown version)",
		CLIOutputFFmpegDownloading:                "Downloading ffmpeg %s (one-time download, ~115–170 MB depending on platform)...\n",
		CLIOutputFFmpegReady:                      "ffmpeg ready at %s\nffprobe at %s\n",
		CLIOutputLoginAPIKeySaved:                 "API key validated and saved.\nProvider %s is now active (config: %s).\n",
		CLIOutputLoginOAuthDone:                   "OAuth login completed and token validated.\nProvider %s is now active (config: %s).\n",
		CLIOutputLoginKeyPromptQG:                 "Quebra Galho API key: ",
		CLIOutputLoginKeyPromptFor:                "API key for %s: ",
		CLIOutputProviderConnectAPIKeySaved:       "API key validated and stored in the credential vault.\n%s\n",
		CLIOutputProviderConnectAgentDone:         "Official client verified. Login stays with it; qg stores no credential.\n%s\nThe client runs its own tools in the project folder, outside qg's sandbox. What it asks to approve follows your permission mode, and qg offers it the subagent tool.\n",
		CLIOutputProviderDisconnectAgent:          "Profile %s removed. The official client's login wasn't touched; to sign out, use the client itself.\n",
		CLIOutputProviderDisconnectAPIKey:         "Disconnected from %s: login and key deleted. The profile is still saved; reconnect with `%s`.\n",
		CLIOutputProviderConnectLineActive:        "Provider %s connected (%s, model %s) and now active.",
		CLIOutputProviderConnectLineInactive:      "Provider %s connected (%s, model %s).",
		CLIOutputProviderConnectMethodAPIKey:      "API key",
		CLIOutputProviderConnectMethodOAuth:       "account",
		CLIOutputProviderConnectMethodAgent:       "official client",
		CLIOutputAuthLogoutNone:                   "No stored credentials for %s.\n",
		CLIOutputAuthLogoutDone:                   "Disconnected from %s.\n",
		CLIOutputAuthTokenRenewed:                 "OAuth token for %s renewed.\n",
		CLIOutputAuthWatching:                     "Watching %s — the token is renewed before it expires. Press Ctrl+C to stop.\n",
		CLIOutputAuthResetDone:                    "Stored OAuth tokens deleted.",
		CLIOutputMCPOAuthSaved:                    "OAuth credentials for %s saved.\n",
		CLIOutputMCPOAuthRemoved:                  "OAuth credentials for %s removed.\n",
		CLIOutputMCPOAuthNoneStored:               "No stored OAuth credentials for %s.\n",
		CLIOutputSkillsListNone:                   "No skills found.",
		CLIOutputProviderAccountsNone:             "  (no accounts)",
		CLIOutputProviderAccountsConnected:        "connected",
		CLIOutputProviderAccountsDisconnected:     "disconnected",
		CLIOutputProviderAccountsInUse:            " [in use]",
		CLIOutputProviderAccountsCreated:          "Account %s (%s) created for %s in %s\n",
		CLIOutputProviderAccountsLoginSkip:        "Login skipped. To sign in later: `qg providers accounts login %s %s`\n",
		CLIOutputProviderAccountsLoginState:       "Account %s (%s) of %s: %s",
		CLIOutputProviderAccountsUseSystem:        "%s now uses the system account (default login) in profiles: %s\n",
		CLIOutputProviderAccountsUse:              "%s now uses account %s (%s) in profiles: %s\n",
		CLIOutputProviderAccountsRenamed:          "Account %s (%s) of %s renamed to %s\n",
		CLIOutputProviderAccountsRemoveDry:        "Nothing was removed. This would delete account %s (%s) of %s: %s\n",
		CLIOutputProviderAccountsProfilesBack:     "Profiles %s would return to the system account.\n",
		CLIOutputProviderAccountsRemoveHint:       "To actually remove it, run: `qg providers accounts remove %s %s --yes`\n",
		CLIOutputProviderAccountsRemoved:          "Account %s (%s) of %s removed: %s\n",
		CLIOutputProviderAccountsProfilesReturned: "Profiles %s returned to the system account.\n",
		CLIOutputDoctorTitle:                      "qg doctor report (%s)",
		CLIOutputDoctorResult:                     "Result: %s",
		CLIOutputDoctorPass:                       "ok",
		CLIOutputDoctorFail:                       "failed",
		CLIOutputContextTitle:                     "QG context report",
		CLIOutputContextLineFolder:                "folder: %s",
		CLIOutputContextLineProvider:              "provider: %s",
		CLIOutputContextLineModel:                 "model: %s",
		CLIOutputContextLineAPIModel:              "API model: %s",
		CLIOutputContextLineUsage:                 "usage: %s/%s tokens (%.1f%%)",
		CLIOutputContextLineUsageUnknown:          "usage: %s tokens (unknown context window)",
		CLIOutputContextLineGuidelines:            "project guidelines: %s",
		CLIOutputContextCategoriesTitle:           "Categories:",
		CLIOutputContextCategoryLine:              "  %s: %s tokens (%.1f%%)",
		CLIOutputContextCategoryTokensOnly:        "  %s: %s tokens",
		CLIOutputContextToolsOne:                  "tool: %d exposed",
		CLIOutputContextToolsOther:                "tools: %d exposed",
		CLIOutputContextAvailableOne:              "available",
		CLIOutputContextAvailableOther:            "available",
		CLIOutputContextDeferredOne:               "deferred",
		CLIOutputContextDeferredOther:             "deferred",
		CLIOutputContextCatSystemPrompt:           "System prompt",
		CLIOutputContextCatGuidelines:             "Project guidelines",
		CLIOutputContextCatWorkspaceMap:           "Workspace map",
		CLIOutputContextCatWorkspaceMapError:      "Workspace map (error: %s)",
		CLIOutputContextCatTools:                  "Tools",
		CLIOutputContextCatFree:                   "Free",
	} {
		catalogs[EN][key] = text
	}
}
