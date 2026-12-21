package i18n

const (
	CLIErrorProviderOfficialAccountNoKey  Key = "cli.error.provider.officialAccountNoKey"
	CLIErrorProviderNotConnected          Key = "cli.error.provider.notConnected"
	CLIErrorProviderNeedsBaseURL          Key = "cli.error.provider.needsBaseURL"
	CLIErrorAuthMethodOfficialOnly        Key = "cli.error.provider.authMethodOfficialOnly"
	CLIErrorBaseURLNotForOfficial         Key = "cli.error.provider.baseURLNotForOfficial"
	CLIErrorBaseURLNotFor                 Key = "cli.error.provider.baseURLNotFor"
	CLIErrorFFmpegBaseURLNeedsURL         Key = "cli.error.ffmpeg.baseURLNeedsURL"
	CLIErrorContinueResumeInteractiveOnly Key = "cli.error.app.continueResumeInteractiveOnly"
	CLIErrorModelRootInteractiveOnly      Key = "cli.error.app.modelRootInteractiveOnly"
	CLIErrorModelNotForOfficial           Key = "cli.error.provider.modelNotForOfficial"
	CLIErrorNoBrowserInteractiveOnly      Key = "cli.error.app.noBrowserInteractiveOnly"
	CLIErrorReasoningRootInteractiveOnly  Key = "cli.error.app.reasoningRootInteractiveOnly"
	CLIErrorWorktreeRootInteractiveOnly   Key = "cli.error.app.worktreeRootInteractiveOnly"
	CLIErrorFFmpegRootNeedsDir            Key = "cli.error.ffmpeg.rootNeedsDir"
	CLIErrorUpdateTargetWithApply         Key = "cli.error.update.targetWithApply"
	CLIErrorAPIKeyRequired                Key = "cli.error.login.apiKeyRequired"
	CLIErrorChangesLoadConfig             Key = "cli.error.workflows.loadConfig"
	CLIErrorLoginOAuth                    Key = "cli.error.login.oauth"
	CLIErrorLoginDevice                   Key = "cli.error.login.device"
	CLIErrorLogin                         Key = "cli.error.login.failed"
	CLIErrorProviderConnect               Key = "cli.error.provider.connect"
	CLIErrorChangesCreateProvider         Key = "cli.error.workflows.createProvider"
	CLIErrorChangesPush                   Key = "cli.error.workflows.push"
	CLIErrorChangesCommitMessage          Key = "cli.error.workflows.commitMessage"
	CLIErrorChangesInspect                Key = "cli.error.workflows.inspectChanges"
	CLIErrorUpdateInstall                 Key = "cli.error.update.install"
	CLIErrorResolveUserConfig             Key = "cli.error.mcp.resolveUserConfig"
	CLIErrorResolveWorkspace              Key = "cli.error.workspace.resolve"
	CLIErrorUpdateCheck                   Key = "cli.error.update.check"
	CLIErrorSpecialistSymlinkEdit         Key = "cli.error.specialist.symlinkEdit"
	CLIErrorSpecialistNeedsDescription    Key = "cli.error.specialist.needsDescription"
	CLIErrorUpdateNeedsOption             Key = "cli.error.update.needsOption"
	CLIErrorMCPConfirmClear               Key = "cli.error.mcp.confirmClear"
	CLIErrorUpdateOnlyOne                 Key = "cli.error.update.onlyOne"
	CLIErrorMCPServerDisabled             Key = "cli.error.mcp.serverDisabled"
	CLIErrorMCPServerNotConfigured        Key = "cli.error.mcp.serverNotConfigured"
	CLIErrorMCPServerNotInUserConfig      Key = "cli.error.mcp.serverNotInUserConfig"
	CLIErrorSessionNotFound               Key = "cli.error.sessions.notFound"
	CLIErrorAccountSystemRemove           Key = "cli.error.providerAccounts.systemRemove"
	CLIErrorAccountSystemRename           Key = "cli.error.providerAccounts.systemRename"
	CLIErrorAccountSystemLogin            Key = "cli.error.providerAccounts.systemLogin"
	CLIErrorSessionNoCwd                  Key = "cli.error.sessions.noCwd"
	CLIErrorMCPApprovalCancelled          Key = "cli.error.mcp.approvalCancelled"
	CLIErrorCronListUnexpectedArg         Key = "cli.error.cron.listUnexpectedArg"
	CLIErrorTrustListUnexpectedArg        Key = "cli.error.trust.listUnexpectedArg"
	CLIErrorWorktreePathTwice             Key = "cli.error.worktrees.pathTwice"
	CLIErrorChangesUnknown                Key = "cli.error.workflows.unknownChanges"
	CLIErrorSessionsUnknown               Key = "cli.error.sessions.unknown"
	CLIErrorSpecialistUnknown             Key = "cli.error.specialist.unknown"
	CLIErrorUsageUnknown                  Key = "cli.error.usage.unknown"
	CLIErrorWorktreesUnknown              Key = "cli.error.worktrees.unknown"
	CLIErrorProviderConnectCancelled      Key = "cli.error.provider.connectCancelled"
	CLIErrorDaemonAttachOneID             Key = "cli.error.daemon.attachOneID"
	CLIErrorDaemonAttachNeedsID           Key = "cli.error.daemon.attachNeedsID"
	CLIErrorDaemonLinkNeeds               Key = "cli.error.daemon.linkNeeds"
	CLIErrorDaemonRunNeedsPrompt          Key = "cli.error.daemon.runNeedsPrompt"
	CLIErrorDaemonRunNeedsSession         Key = "cli.error.daemon.runNeedsSession"
	CLIErrorDaemonServeRemoteNeedsAddr    Key = "cli.error.daemon.serveRemoteNeedsAddr"
	CLIErrorDaemonStatusArgs              Key = "cli.error.daemon.statusArgs"
	CLIErrorDaemonStopArgs                Key = "cli.error.daemon.stopArgs"
	CLIErrorSpecialistNotFound            Key = "cli.error.specialist.notFound"
	CLIErrorSpecialistQGNotFound          Key = "cli.error.specialist.qgNotFound"
	CLIErrorSearchNeedsTerm               Key = "cli.error.search.needsTerm"
	CLIErrorDaemonLinkFlag                Key = "cli.error.daemon.linkFlag"
	CLIErrorDaemonServeRemoteFlag         Key = "cli.error.daemon.serveRemoteFlag"
	CLIErrorDaemonStartFlag               Key = "cli.error.daemon.startFlag"
	CLIErrorCronFlag                      Key = "cli.error.cron.unknownFlag"
	CLIErrorCronListFlag                  Key = "cli.error.cron.listFlag"
	CLIErrorTrustListFlag                 Key = "cli.error.trust.listFlag"
	CLIErrorTrustRemoveFlag               Key = "cli.error.trust.removeFlag"
	CLIErrorWorktreesReleaseFlag          Key = "cli.error.worktrees.releaseFlag"
	CLIErrorToolsListFlag                 Key = "cli.error.distribution.toolsListFlag"
	CLIErrorToolsMakeFlag                 Key = "cli.error.distribution.toolsMakeFlag"
	CLIErrorChangesNeedsTitle             Key = "cli.error.workflows.needsTitle"
	CLIErrorChangesNothingToCommit        Key = "cli.error.workflows.nothingToCommit"
	CLIErrorHookNotConfigured             Key = "cli.error.hooks.notConfigured"
	CLIErrorProviderAccountsNoProfile     Key = "cli.error.providerAccounts.noProfile"
	CLIErrorChangesNoProvider             Key = "cli.error.workflows.noProvider"
	CLIErrorAccountNoAPIKey               Key = "cli.error.account.noAPIKey"
	CLIErrorSpecialistInternalEdit        Key = "cli.error.specialist.internalEdit"
	CLIErrorToolsDirNotFound              Key = "cli.error.distribution.toolsDirNotFound"
	CLIErrorPluginsDirNotFound            Key = "cli.error.distribution.pluginsDirNotFound"
	CLIErrorSkillsDirNotFound             Key = "cli.error.distribution.skillsDirNotFound"
	CLIErrorPRRemoteEmpty                 Key = "cli.error.workflows.prRemoteEmpty"
	CLIErrorFFmpegUnknownOption           Key = "cli.error.ffmpeg.unknownOption"
	CLIErrorPluginRemoveJSON              Key = "cli.error.distribution.pluginRemoveJSON"
	CLIErrorProviderNotInCatalog          Key = "cli.error.provider.notInCatalog"
	CLIErrorAuthResetConfirm              Key = "cli.error.auth.resetConfirm"
	CLIErrorMCPNoTerminal                 Key = "cli.error.mcp.noTerminal"
	CLIErrorSessionsListArgs              Key = "cli.error.sessions.listArgs"
	CLIErrorSkillNotFound                 Key = "cli.error.distribution.skillNotFound"
	CLIErrorSkillRemoveJSON               Key = "cli.error.distribution.skillRemoveJSON"
	CLIErrorHooksUnknown                  Key = "cli.error.extensions.hooksUnknown"
	CLIErrorHooksRequired                 Key = "cli.error.extensions.hooksRequired"
	CLIErrorMCPUnknown                    Key = "cli.error.extensions.mcpUnknown"
	CLIErrorMCPRequired                   Key = "cli.error.extensions.mcpRequired"
	CLIErrorMCPPermissionsUnknown         Key = "cli.error.extensions.mcpPermissionsUnknown"
	CLIErrorMCPPermissionsRequired        Key = "cli.error.extensions.mcpPermissionsRequired"
	CLIErrorMCPToolsUnknown               Key = "cli.error.extensions.mcpToolsUnknown"
	CLIErrorMCPToolsRequired              Key = "cli.error.extensions.mcpToolsRequired"
	CLIErrorPluginsUnknown                Key = "cli.error.extensions.pluginsUnknown"
	CLIErrorPluginsRequired               Key = "cli.error.extensions.pluginsRequired"
	CLIErrorSkillsUnknown                 Key = "cli.error.distribution.skillsUnknown"
	CLIErrorToolsUnknown                  Key = "cli.error.distribution.toolsUnknown"
	CLIErrorToolsRequired                 Key = "cli.error.distribution.toolsRequired"
	CLIErrorToolsMakeOneName              Key = "cli.error.distribution.toolsMakeOneName"
	CLIErrorContinueResumeBoth            Key = "cli.error.app.continueResumeBoth"
	CLIErrorUsageScope                    Key = "cli.error.usage.scope"
	CLIErrorWorktreesReleaseNeedsPath     Key = "cli.error.worktrees.releaseNeedsPath"
	CLIErrorFFmpegUsage                   Key = "cli.error.ffmpeg.usage"
	CLIErrorAccountsAddUsage              Key = "cli.error.providerAccounts.addUsage"
	CLIErrorAccountsListUsage             Key = "cli.error.providerAccounts.listUsage"
	CLIErrorAccountsLoginUsage            Key = "cli.error.providerAccounts.loginUsage"
	CLIErrorAccountsRemoveUsage           Key = "cli.error.providerAccounts.removeUsage"
	CLIErrorAccountsRenameUsage           Key = "cli.error.providerAccounts.renameUsage"
	CLIErrorAccountsUseUsage              Key = "cli.error.providerAccounts.useUsage"
	CLIErrorFlagRequiresValue             Key = "cli.error.flag.requiresValue"
	CLIErrorSessionsNeedsID               Key = "cli.error.sessions.needsID"
	CLIErrorDistributionAddSource         Key = "cli.error.distribution.addSource"
	CLIErrorPluginsInfoOneID              Key = "cli.error.distribution.pluginsInfoOneID"
	CLIErrorDistributionOneName           Key = "cli.error.distribution.oneName"
	CLIErrorHooksEventInvalid             Key = "cli.error.hooks.eventInvalid"
	CLIErrorObservabilityInvalidInt       Key = "cli.error.observability.invalidInt"
	CLIErrorProviderConnectUsage          Key = "cli.error.provider.connectUsage"
	CLIErrorAPIKeyBothFlags               Key = "cli.error.provider.apiKeyBothFlags"
	CLIErrorSessionsKindInvalid           Key = "cli.error.sessions.kindInvalid"
	CLIErrorSessionsKindOnlyList          Key = "cli.error.sessions.kindOnlyList"
	CLIErrorSessionsRewindFlags           Key = "cli.error.sessions.rewindFlags"
	CLIErrorSessionsCompactFlags          Key = "cli.error.sessions.compactFlags"
	CLIErrorSessionsRmLocked              Key = "cli.error.sessions.rmLocked"
	CLIErrorSessionsPruneNeedsCriteria    Key = "cli.error.sessions.pruneNeedsCriteria"
	CLIErrorSessionsPruneArgs             Key = "cli.error.sessions.pruneArgs"
	CLIErrorSessionsPruneFlags            Key = "cli.error.sessions.pruneFlags"
	CLIErrorSessionsOlderThanInvalid      Key = "cli.error.sessions.olderThanInvalid"
	CLIErrorUpdateTimeoutFormat           Key = "cli.error.update.timeoutFormat"
	CLIErrorUpdateTimeoutPositive         Key = "cli.error.update.timeoutPositive"
	CLIErrorUpdateTargetEmpty             Key = "cli.error.update.targetEmpty"
	CLIErrorUsageUnknownFlag              Key = "cli.error.usage.unknownFlag"
	CLIErrorUsageUnexpectedArg            Key = "cli.error.usage.unexpectedArg"
	CLIErrorUsageInvalidDate              Key = "cli.error.usage.invalidDate"
	CLIErrorUsageSinceInvalid             Key = "cli.error.usage.sinceInvalid"
	CLIErrorChangesMessageCommitOnly      Key = "cli.error.workflows.messageCommitOnly"
	CLIErrorChangesMessageAutoBoth        Key = "cli.error.workflows.messageAutoBoth"
	CLIErrorChangesDryRunOnly             Key = "cli.error.workflows.dryRunOnly"
	CLIErrorChangesAutoOnly               Key = "cli.error.workflows.autoOnly"
	CLIErrorChangesBaseOnly               Key = "cli.error.workflows.baseOnly"
	CLIErrorChangesRemoteForceOnly        Key = "cli.error.workflows.remoteForceOnly"
	CLIErrorChangesTitleOnlyPR            Key = "cli.error.workflows.titleOnlyPR"
	CLIErrorChangesYesOnly                Key = "cli.error.workflows.yesOnly"
	CLIErrorWorkflowsPositiveInt          Key = "cli.error.workflows.positiveInt"
	CLIErrorBackendsFlag                  Key = "cli.error.backends.unknownFlag"
	CLIErrorBackendsDoctorFlag            Key = "cli.error.backends.doctorUnknownFlag"
	CLIErrorContextFlag                   Key = "cli.error.context.unknownFlag"
	CLIErrorContextUnexpectedArg          Key = "cli.error.context.unexpectedArg"
	CLIErrorDistributionAddFlag           Key = "cli.error.distribution.addFlag"
	CLIErrorPluginsInfoFlag               Key = "cli.error.distribution.pluginsInfoFlag"
	CLIErrorDistributionUnknownFlag       Key = "cli.error.distribution.unknownFlag"
	CLIErrorAppUnknownCommand             Key = "cli.error.app.unknownCommand"
	CLIErrorAppRunHelp                    Key = "cli.error.app.runHelp"
	CLIErrorExecMCPNotConnectedMode       Key = "cli.error.execMcp.notConnectedMode"
	CLIErrorExecMCPNotConnectedTools      Key = "cli.error.execMcp.notConnectedTools"
	CLIErrorExecMCPServerFailed           Key = "cli.error.execMcp.serverFailed"
	CLIErrorExecSessionRecording          Key = "cli.error.execSessions.recording"
	CLIErrorPluginActivation              Key = "cli.error.plugin.activation"
	CLIErrorCronReschedule                Key = "cli.error.cron.reschedule"
	CLIErrorCronClaim                     Key = "cli.error.cron.claim"
	CLIErrorCronReread                    Key = "cli.error.cron.reread"
	CLIErrorCronRecordRun                 Key = "cli.error.cron.recordRun"
	CLIErrorCronSaveState                 Key = "cli.error.cron.saveState"
	CLIErrorCronUnknownSubcommand         Key = "cli.error.cron.unknownSubcommand"
	CLIErrorCronAddFlag                   Key = "cli.error.cron.addFlag"
	CLIErrorCronExtraArgs                 Key = "cli.error.cron.extraArgs"
	CLIErrorCronUnknownRecipe             Key = "cli.error.cron.unknownRecipe"
	CLIErrorCronNeedsExpression           Key = "cli.error.cron.needsExpression"
	CLIErrorCronNeverFires                Key = "cli.error.cron.neverFires"
	CLIErrorCronNeedsID                   Key = "cli.error.cron.needsID"
	CLIErrorCronUsage                     Key = "cli.error.cron.usage"
	CLIErrorCronRunFlag                   Key = "cli.error.cron.runFlag"
	CLIErrorDaemonUnknownSubcommand       Key = "cli.error.daemon.unknownSubcommand"
	CLIErrorFFmpegNotFound                Key = "cli.error.ffmpeg.notFound"
	CLIErrorBrowserOpen                   Key = "cli.error.browser.open"
	CLIErrorMCPApprovePrompt              Key = "cli.error.mcp.approvePrompt"
	CLIErrorMCPApproveConfirm             Key = "cli.error.mcp.approveConfirm"
	CLIErrorAccountDirKept                Key = "cli.error.providerAccounts.dirKept"
	CLIErrorProviderPlanHint              Key = "cli.error.provider.planHint"
	CLIErrorProviderEnvOverride           Key = "cli.error.provider.envOverride"
	CLIErrorProviderKeyDelete             Key = "cli.error.provider.keyDelete"
	CLIErrorProviderOAuthDelete           Key = "cli.error.provider.oauthDelete"
	CLIErrorProviderOAuthMove             Key = "cli.error.provider.oauthMove"
	CLIErrorAPIKeyArgvWarning             Key = "cli.error.login.apiKeyArgvWarning"
	CLIErrorAPIKeyPrompt                  Key = "cli.error.login.apiKeyPrompt"
	CLIErrorSandboxUnavailable            Key = "cli.error.sandbox.unavailable"
	CLIErrorSandboxWindowsNoSetup         Key = "cli.error.sandbox.windowsNoSetup"
	CLIErrorStatuslineProjectIgnored      Key = "cli.error.tuiRuntime.statuslineProjectIgnored"
	CLIErrorProvidersProjectIgnored       Key = "cli.error.tuiRuntime.providersProjectIgnored"
	CLIErrorUpdateNotActive               Key = "cli.error.update.notActive"
	CLIErrorUpdateNoticeFailed            Key = "cli.error.update.noticeFailed"
	CLIErrorUpdateInstallFailed           Key = "cli.error.update.installFailed"
	CLIErrorWarningPrefix                 Key = "cli.error.warningPrefix"
	CLIErrorAuthLoginRemoved              Key = "cli.error.auth.loginRemoved"
	CLIErrorSessionParentNotFound         Key = "cli.error.sessions.parentNotFound"
	CLIErrorSessionInvalidID              Key = "cli.error.sessions.invalidID"
	CLIExecUnsafeSkip                     Key = "cli.exec.unsafeSkip"
	CLIExecUnsafeAutoHigh                 Key = "cli.exec.unsafeAutoHigh"
	CLIExecUnsafePermissionMode           Key = "cli.exec.unsafePermissionMode"
	CLIExecRunCancelledSignal             Key = "cli.exec.runCancelledSignal"
	CLIExecRunStoppedUnfinished           Key = "cli.exec.runStoppedUnfinished"
	CLIExecResponseCutOff                 Key = "cli.exec.responseCutOff"
	CLIExecResponseWithheld               Key = "cli.exec.responseWithheld"
	CLIExecNoProvider                     Key = "cli.exec.noProvider"
	CLIExecKeyEnvHint                     Key = "cli.exec.keyEnvHint"
	CLIExecScratchOne                     Key = "cli.exec.scratchOne"
	CLIExecScratchOther                   Key = "cli.exec.scratchOther"
	CLIExecPermissionPrompt               Key = "cli.exec.permissionPrompt"
	CLIExecPermissionAllowed              Key = "cli.exec.permissionAllowed"
	CLIExecPermissionDenied               Key = "cli.exec.permissionDenied"
	CLIExecPermissionCancelled            Key = "cli.exec.permissionCancelled"
	CLIExecJudgeAllowed                   Key = "cli.exec.judgeAllowed"
	CLIExecWarningPrefix                  Key = "cli.exec.warningPrefix"
	AgentPermissionReading                Key = "agent.permission.reading"
	AgentPermissionWriting                Key = "agent.permission.writing"
	AgentPermissionNetwork                Key = "agent.permission.network"
	AgentPermissionSandboxRequired        Key = "agent.permission.sandboxRequired"
	AgentPermissionSandboxEscalated       Key = "agent.permission.sandboxEscalated"
	AgentPermissionSandboxLimited         Key = "agent.permission.sandboxLimited"
	AgentPermissionWorkspaceWrite         Key = "agent.permission.workspaceWrite"
	AgentPermissionDestructive            Key = "agent.permission.destructive"
	AgentPermissionAdditional             Key = "agent.permission.additional"
	AgentPermissionToolApproval           Key = "agent.permission.toolApproval"
	AgentPermissionCancelledTUI           Key = "agent.permission.cancelledTUI"
	AgentPermissionRunSuperseded          Key = "agent.permission.runSuperseded"
	AgentPermissionPromptUnavailable      Key = "agent.permission.promptUnavailable"
	AgentPermissionRunCancelled           Key = "agent.permission.runCancelled"
	AgentPermissionHookBlocked            Key = "agent.permission.hookBlocked"
	CLIErrorAppNoSessionToResume          Key = "cli.error.app.noSessionToResume"
	CLIErrorAppInvalidSession             Key = "cli.error.app.invalidSession"
	CLIErrorAppSessionNotFound            Key = "cli.error.app.sessionNotFound"
	CLIErrorAppSessionNotResumable        Key = "cli.error.app.sessionNotResumable"
	CLIErrorAppContinueOneID              Key = "cli.error.app.continueOneID"
	CLIErrorAppResumeOneID                Key = "cli.error.app.resumeOneID"
	CLIErrorAppInvalidSessionID           Key = "cli.error.app.invalidSessionID"
	CLIErrorAppReasoningNeedsLevel        Key = "cli.error.app.reasoningNeedsLevel"
	CLIErrorAuthStorageInvalid            Key = "cli.error.auth.storageInvalid"
	CLIErrorResolveWorkspaceErr           Key = "cli.error.workspace.resolveErr"
	CLIErrorMCPOAuthNotDeclared           Key = "cli.error.mcp.oauthNotDeclared"
	CLIErrorDevinMultiAccounts            Key = "cli.error.providerAccounts.devinMulti"
	CLIErrorMultiAccounts                 Key = "cli.error.providerAccounts.multi"
	CLIErrorProviderConfigInvalid         Key = "cli.error.provider.configInvalid"
	CLIErrorOAuthExpired                  Key = "cli.error.provider.oauthExpired"
	CLIErrorOAuthOldRejected              Key = "cli.error.provider.oauthOldRejected"
	CLIErrorOAuthBoundOther               Key = "cli.error.provider.oauthBoundOther"
	CLIErrorOAuthAccountNoLogin           Key = "cli.error.provider.oauthAccountNoLogin"
	CLIErrorOAuthAccountRead              Key = "cli.error.provider.oauthAccountRead"
	CLIErrorOAuthNameExists               Key = "cli.error.provider.oauthNameExists"
	CLIErrorProviderProfileNotFound       Key = "cli.error.provider.profileNotFound"
	CLIErrorSpecialistListArgs            Key = "cli.error.specialist.listArgs"
	CLIErrorSpecialistPathArgs            Key = "cli.error.specialist.pathArgs"
	CLIErrorSpecialistEditor              Key = "cli.error.specialist.editor"
	CLIErrorModelNotConversation          Key = "cli.error.tuiRuntime.notConversation"
	CLIErrorChangesCheckRemote            Key = "cli.error.workflows.checkRemote"
	CLIErrorChangesInspectTree            Key = "cli.error.workflows.inspectTree"
	CLIErrorChangesUncommittedChanges     Key = "cli.error.workflows.uncommittedChanges"
	CLIErrorChangesRemoteNoBranches       Key = "cli.error.workflows.remoteNoBranches"
	CLIErrorChangesAheadUnknown           Key = "cli.error.workflows.aheadUnknown"
	CLIErrorChangesNothingToPublish       Key = "cli.error.workflows.nothingToPublish"
	CLIErrorChangesRestoreRef             Key = "cli.error.workflows.restoreRef"
	CLIErrorChangesInspectFails           Key = "cli.error.workflows.inspectFails"
	CLIErrorChangesRestoreKept            Key = "cli.error.workflows.restoreKept"
	CLIErrorChangesRestoreRollback        Key = "cli.error.workflows.restoreRollback"
	CLIErrorChangesRestoreBranch          Key = "cli.error.workflows.restoreBranch"
	CLIErrorUnknownAreaFlag               Key = "cli.error.flag.unknownInArea"
	CLIErrorFlagNeedsValue                Key = "cli.error.flag.needsValue"
	CLIErrorHooksFlagIn                   Key = "cli.error.hooks.unknownFlagIn"
	CLIErrorObservabilitySearchFlag       Key = "cli.error.observability.searchFlag"
	CLIErrorRepoInfoFlag                  Key = "cli.error.repoInfo.unknownFlag"
	CLIErrorUnexpectedAreaArg             Key = "cli.error.arg.unexpectedInArea"
	CLIErrorSpecialistNeedsName           Key = "cli.error.specialist.needsName"
	CLIErrorSpecialistLocation            Key = "cli.error.specialist.location"
	CLIErrorSpecialistEditorEnv           Key = "cli.error.specialist.editorEnv"
	CLIErrorSkillDuplicateWarning         Key = "cli.error.skills.duplicateWarning"
	CLIErrorHooksAddRequires              Key = "cli.error.hooks.addRequires"
	CLIErrorWorktreeNameTwice             Key = "cli.error.worktrees.nameTwice"
	CLIErrorAppContinueEmptyID            Key = "cli.error.app.continueEmptyID"
	CLIErrorAppResumeEmptyID              Key = "cli.error.app.resumeEmptyID"
	CLIErrorAppModelNeedsID               Key = "cli.error.app.modelNeedsID"
	CLIErrorAppThemeNeedsValue            Key = "cli.error.app.themeNeedsValue"
	CLIErrorAppWorktreeEmptyName          Key = "cli.error.app.worktreeEmptyName"
	CLIErrorAppWorktreeDirNeedsPath       Key = "cli.error.app.worktreeDirNeedsPath"
	CLIErrorWorktreeDirRequiresWorktree   Key = "cli.error.app.worktreeDirRequiresWorktree"
	CLIErrorProviderCheckNoActive         Key = "cli.error.provider.checkNoActive"
	CLIErrorProviderAPINeedsKey           Key = "cli.error.provider.apiNeedsKey"
	CLIErrorProviderAPINeedsKeySet        Key = "cli.error.provider.apiNeedsKeySet"
	CLIErrorProviderCheckNext             Key = "cli.error.provider.checkNext"
	CLIErrorProviderCheckMissingKeyNext   Key = "cli.error.provider.checkMissingKeyNext"
	CLIErrorAccountNoQGProvider           Key = "cli.error.account.noQGProvider"
	CLIErrorDaemonReleaseProcess          Key = "cli.error.daemon.releaseProcess"
	CLIErrorDaemonReleaseProcessCleanup   Key = "cli.error.daemon.releaseProcessCleanup"
	CLIErrorDaemonStartTimeout            Key = "cli.error.daemon.startTimeout"
	CLIErrorDaemonStartTimeoutCleanup     Key = "cli.error.daemon.startTimeoutCleanup"
	CLIErrorDaemonSeeLog                  Key = "cli.error.daemon.seeLog"
	CLIErrorUpdateStartupNoWrapper        Key = "cli.error.update.startupNoWrapper"
	CLIErrorDaemonRemoteUnreachable       Key = "cli.error.daemon.remoteUnreachable"
	CLIErrorDaemonNotRunningStart         Key = "cli.error.daemon.notRunningStart"
	CLIErrorChangesCreateBranch           Key = "cli.error.workflows.createBranch"
	CLIErrorChangesAutoNameFallback       Key = "cli.error.workflows.autoNameFallback"
	CLIErrorLoginCommandNotFound          Key = "cli.error.providerAccounts.loginCommandNotFound"
	CLIErrorAccountLoginNotDone           Key = "cli.error.providerAccounts.loginNotDone"
	CLIErrorAccountLoginNotDoneMsg        Key = "cli.error.providerAccounts.loginNotDoneMsg"
	CLIErrorAccountLoginCancelled         Key = "cli.error.providerAccounts.loginCancelled"
	CLIErrorMCPNotReachable               Key = "cli.error.mcp.notReachable"
	CLIErrorTUIModelIgnoredNoProvider     Key = "cli.error.tuiRuntime.modelIgnoredNoProvider"
	CLIErrorTUIModelIgnoredSetup          Key = "cli.error.tuiRuntime.modelIgnoredSetup"
	CLIErrorTUIModelIgnoredNoCredential   Key = "cli.error.tuiRuntime.modelIgnoredNoCredential"
	CLIErrorCronPlaintextWarning          Key = "cli.error.cron.plaintextWarning"
	CLIErrorAccountKeychainNote           Key = "cli.error.providerAccounts.keychainNote"
	CLIErrorLogoutDisconnectedNone        Key = "cli.error.logout.disconnectedNone"
	CLIErrorLogoutDisconnected            Key = "cli.error.logout.disconnected"
	CLIErrorLogoutEnvStillActive          Key = "cli.error.logout.envStillActive"
	CLIErrorMCPOAuthOpenURL               Key = "cli.error.mcp.oauthOpenURL"
	CLIErrorLoginDeviceApprove            Key = "cli.error.login.deviceApprove"
	CLIErrorProviderOAuthOpenURL          Key = "cli.error.provider.oauthOpenURL"
	CLIErrorProviderRemoveNoneLeft        Key = "cli.error.provider.removeNoneLeft"
)

func init() {
	for key, text := range map[Key]string{
		CLIErrorProviderOfficialAccountNoKey:  "%s entra pela conta do cliente oficial: não use --api-key nem --api-key-stdin",
		CLIErrorProviderNotConnected:          "%s não está conectado; nada foi removido",
		CLIErrorProviderNeedsBaseURL:          "%s precisa de --base-url <url> (ex.: https://gateway.example.com/v1)",
		CLIErrorAuthMethodOfficialOnly:        "--auth-method só vale para o login pelo cliente oficial (claude-agent, codex-agent, grok-agent, antigravity-agent, devin-agent)",
		CLIErrorBaseURLNotForOfficial:         "--base-url não vale para %s: o cliente oficial usa o endereço dele",
		CLIErrorBaseURLNotFor:                 "--base-url não vale para %s; para outro endpoint compatível com OpenAI use `qg providers connect custom --base-url <url>`",
		CLIErrorFFmpegBaseURLNeedsURL:         "--base-url precisa de uma URL",
		CLIErrorContinueResumeInteractiveOnly: "--continue e --resume servem só para o TUI interativo (sem subcomando); para execuções únicas use `qg exec --resume`",
		CLIErrorModelRootInteractiveOnly:      "--model na raiz serve só para o TUI interativo; para execuções únicas use `qg exec -m <modelo>`",
		CLIErrorModelNotForOfficial:           "--model não vale para %s: o modelo é escolhido dentro do cliente oficial",
		CLIErrorNoBrowserInteractiveOnly:      "--no-browser serve só para o TUI interativo (veja `qg login --help` para a flag de login)",
		CLIErrorReasoningRootInteractiveOnly:  "--reasoning-effort na raiz serve só para o TUI interativo; para execuções únicas use `qg exec -r <nível>`",
		CLIErrorWorktreeRootInteractiveOnly:   "--worktree e --worktree-dir na raiz servem só para o TUI interativo; para execuções únicas use `qg exec --worktree`",
		CLIErrorFFmpegRootNeedsDir:            "--root precisa de um diretório",
		CLIErrorUpdateTargetWithApply:         "--target não pode ser combinado com --apply; ele só verifica artefatos de release para --check.",
		CLIErrorAPIKeyRequired:                "Chave de API obrigatória: cole quando for pedido ou use --api-key-stdin",
		CLIErrorChangesLoadConfig:             "Não foi possível carregar a configuração. Detalhe: %v",
		CLIErrorLoginOAuth:                    "Não foi possível concluir o login OAuth. Detalhe: %s",
		CLIErrorLoginDevice:                   "Não foi possível concluir o login via dispositivo. Detalhe: %s",
		CLIErrorLogin:                         "Não foi possível concluir o login. Detalhe: %s",
		CLIErrorProviderConnect:               "Não foi possível conectar. Detalhe: %s",
		CLIErrorChangesCreateProvider:         "Não foi possível criar o provedor. Detalhe: %v",
		CLIErrorChangesPush:                   "Não foi possível enviar automaticamente. Detalhe: %v",
		CLIErrorChangesCommitMessage:          "Não foi possível gerar a mensagem de commit. Detalhe: %v",
		CLIErrorChangesInspect:                "Não foi possível inspecionar as alterações. Detalhe: %v",
		CLIErrorUpdateInstall:                 "Não foi possível instalar a atualização. Detalhe: %s",
		CLIErrorResolveUserConfig:             "Não foi possível resolver a configuração do usuário. Detalhe: %s",
		CLIErrorResolveWorkspace:              "Não foi possível resolver a pasta de trabalho. Detalhe: %s",
		CLIErrorUpdateCheck:                   "Não foi possível verificar atualizações. Detalhe: %s",
		CLIErrorSpecialistSymlinkEdit:         "Não é possível editar um especialista que é symlink: %s",
		CLIErrorSpecialistNeedsDescription:    "O especialista %q precisa de uma descrição (--description).",
		CLIErrorUpdateNeedsOption:             "Passe --check para verificar atualizações ou --apply para instalar uma (ou use `qg upgrade`).",
		CLIErrorMCPConfirmClear:               "Passe --confirm para apagar todas as permissões MCP persistentes.",
		CLIErrorUpdateOnlyOne:                 "Passe apenas uma das opções: --check ou --apply.",
		CLIErrorMCPServerDisabled:             "Servidor MCP %q está desativado",
		CLIErrorMCPServerNotConfigured:        "Servidor MCP %q não está configurado",
		CLIErrorMCPServerNotInUserConfig:      "Servidor MCP %s não está configurado na configuração do usuário",
		CLIErrorSessionNotFound:               "Sessão QG não encontrada: %s",
		CLIErrorAccountSystemRemove:           "a conta sistema não pode ser removida",
		CLIErrorAccountSystemRename:           "a conta sistema não pode ser renomeada",
		CLIErrorAccountSystemLogin:            "a conta sistema usa o login padrão do cliente; entre com o próprio cliente oficial",
		CLIErrorSessionNoCwd:                  "a sessão não tem pasta de trabalho registrada (cwd); não é possível restaurar os arquivos",
		CLIErrorMCPApprovalCancelled:          "aprovação cancelada",
		CLIErrorCronListUnexpectedArg:         "argumento inesperado em cron list: %q",
		CLIErrorTrustListUnexpectedArg:        "argumento inesperado em trust list: %q",
		CLIErrorWorktreePathTwice:             "caminho da worktree informado mais de uma vez",
		CLIErrorChangesUnknown:                "comando changes desconhecido %q",
		CLIErrorSessionsUnknown:               "comando sessions desconhecido %q",
		CLIErrorSpecialistUnknown:             "comando specialist desconhecido %q",
		CLIErrorUsageUnknown:                  "comando usage desconhecido %q (o relatório local fica em qg usage report)",
		CLIErrorWorktreesUnknown:              "comando worktrees desconhecido %q",
		CLIErrorProviderConnectCancelled:      "conexão cancelada; nada foi salvo",
		CLIErrorDaemonAttachOneID:             "daemon attach aceita exatamente um id <session>",
		CLIErrorDaemonAttachNeedsID:           "daemon attach exige um id <session>",
		CLIErrorDaemonLinkNeeds:               "daemon link exige --remote, --repo e --id (ou --show <file>)",
		CLIErrorDaemonRunNeedsPrompt:          "daemon run exige --prompt <texto> ou argumentos do exec",
		CLIErrorDaemonRunNeedsSession:         "daemon run exige --session <id>",
		CLIErrorDaemonServeRemoteNeedsAddr:    "daemon serve-remote exige --addr <host:port>",
		CLIErrorDaemonStatusArgs:              "daemon status não aceita argumentos",
		CLIErrorDaemonStopArgs:                "daemon stop não aceita argumentos",
		CLIErrorSpecialistNotFound:            "especialista não encontrado: %s",
		CLIErrorSpecialistQGNotFound:          "Especialista QG não encontrado: %s",
		CLIErrorSearchNeedsTerm:               "exige o termo de busca. Use `qg search <termo>`.",
		CLIErrorDaemonLinkFlag:                "flag desconhecida %q para daemon link",
		CLIErrorDaemonServeRemoteFlag:         "flag desconhecida %q para daemon serve-remote",
		CLIErrorDaemonStartFlag:               "flag desconhecida %q para daemon start",
		CLIErrorCronFlag:                      "flag desconhecida em cron %s: %q",
		CLIErrorCronListFlag:                  "flag desconhecida em cron list: %q",
		CLIErrorTrustListFlag:                 "flag desconhecida em trust list: %q",
		CLIErrorTrustRemoveFlag:               "flag desconhecida em trust remove: %q",
		CLIErrorWorktreesReleaseFlag:          "flag desconhecida em worktrees release: %q",
		CLIErrorToolsListFlag:                 "flag tools list desconhecida %q",
		CLIErrorToolsMakeFlag:                 "flag tools make desconhecida %q",
		CLIErrorChangesNeedsTitle:             "informe --fill ou --title para rodar sem interação",
		CLIErrorChangesNothingToCommit:        "nada para commitar",
		CLIErrorHookNotConfigured:             "nenhum hook chamado %s configurado em %s",
		CLIErrorProviderAccountsNoProfile:     "nenhum perfil de %s conectado; rode `qg providers connect %s` primeiro",
		CLIErrorChangesNoProvider:             "nenhum provedor configurado para gerar a mensagem de commit",
		CLIErrorAccountNoAPIKey:               "nenhuma chave de API do Quebra Galho: rode qg login (ou qg login --device, ou exporte QG_API_KEY)",
		CLIErrorSpecialistInternalEdit:        "não dá para editar o especialista interno %q: ele é só leitura. Crie um especialista de usuário ou de projeto com o mesmo nome.",
		CLIErrorToolsDirNotFound:              "não foi possível localizar a pasta de ferramentas",
		CLIErrorPluginsDirNotFound:            "não foi possível localizar a pasta de plugins",
		CLIErrorSkillsDirNotFound:             "não foi possível localizar a pasta de skills",
		CLIErrorPRRemoteEmpty:                 "não é possível abrir pull request no remoto %s, que ainda está vazio; envie primeiro a branch padrão",
		CLIErrorFFmpegUnknownOption:           "opção desconhecida para qg ffmpeg: %s",
		CLIErrorPluginRemoveJSON:              "plugin remove não aceita --json",
		CLIErrorProviderNotInCatalog:          "provedor %q não está no catálogo; veja `qg providers catalog`",
		CLIErrorAuthResetConfirm:              "qg auth reset apaga todos os logins OAuth guardados e os tokens MCP compartilhados; rode de novo com --confirm para confirmar",
		CLIErrorMCPNoTerminal:                 "sem terminal interativo: use --yes para aprovar",
		CLIErrorSessionsListArgs:              "sessions list não aceita argumentos posicionais",
		CLIErrorSkillNotFound:                 "skill %q não encontrada",
		CLIErrorSkillRemoveJSON:               "skill remove não aceita --json",
		CLIErrorHooksUnknown:                  "subcomando hooks desconhecido %q",
		CLIErrorHooksRequired:                 "subcomando hooks obrigatório. Use `qg hooks list`.",
		CLIErrorMCPUnknown:                    "subcomando mcp desconhecido %q",
		CLIErrorMCPRequired:                   "subcomando mcp obrigatório. Use `qg mcp permissions list`.",
		CLIErrorMCPPermissionsUnknown:         "subcomando mcp permissions desconhecido %q",
		CLIErrorMCPPermissionsRequired:        "subcomando mcp permissions obrigatório. Use `qg mcp permissions list`.",
		CLIErrorMCPToolsUnknown:               "subcomando mcp tools desconhecido %q",
		CLIErrorMCPToolsRequired:              "subcomando mcp tools obrigatório. Use `qg mcp tools list`.",
		CLIErrorPluginsUnknown:                "subcomando plugins desconhecido %q",
		CLIErrorPluginsRequired:               "subcomando plugins obrigatório. Use `qg plugins list`.",
		CLIErrorSkillsUnknown:                 "subcomando skills desconhecido %q",
		CLIErrorToolsUnknown:                  "subcomando tools desconhecido %q",
		CLIErrorToolsRequired:                 "subcomando tools obrigatório. Use `qg tools make <name>` ou `qg tools list`.",
		CLIErrorToolsMakeOneName:              "tools make aceita um único nome de ferramenta",
		CLIErrorContinueResumeBoth:            "use --continue ou --resume, não ambos",
		CLIErrorUsageScope:                    "valor inválido para --scope: %q. Use user ou key.",
		CLIErrorWorktreesReleaseNeedsPath:     "worktrees release precisa do caminho da worktree",
		CLIErrorFFmpegUsage:                   "uso: qg ffmpeg [status|baixar]",
		CLIErrorAccountsAddUsage:              "uso: qg providers accounts add <catalog-id> <nome> [--no-login]",
		CLIErrorAccountsListUsage:             "uso: qg providers accounts list [<catalog-id>] [--json]",
		CLIErrorAccountsLoginUsage:            "uso: qg providers accounts login <catalog-id> <conta>",
		CLIErrorAccountsRemoveUsage:           "uso: qg providers accounts remove <catalog-id> <conta> [--yes]",
		CLIErrorAccountsRenameUsage:           "uso: qg providers accounts rename <catalog-id> <conta> <novo-nome>",
		CLIErrorAccountsUseUsage:              "uso: qg providers accounts use <catalog-id> <conta|sistema>",
		CLIErrorFlagRequiresValue:             "%s exige um valor",
		CLIErrorSessionsNeedsID:               "%s precisa do id da sessão",
		CLIErrorDistributionAddSource:         "%s add aceita uma única origem (URL git ou caminho)",
		CLIErrorPluginsInfoOneID:              "plugins info aceita um único id",
		CLIErrorDistributionOneName:           "%s aceita um único nome",
		CLIErrorHooksEventInvalid:             "valor inválido para --event: %q; valores válidos: beforeTool, afterTool, sessionStart, sessionEnd, specialistStart, specialistStop, permissionRequest, askUser",
		CLIErrorObservabilityInvalidInt:       "%s inválido %q. Esperado um inteiro não negativo.",
		CLIErrorProviderConnectUsage:          "uso: qg providers connect <catálogo> [flags] (veja `qg providers catalog`)",
		CLIErrorAPIKeyBothFlags:               "use --api-key ou --api-key-stdin, não os dois",
		CLIErrorSessionsKindInvalid:           "valor inválido para --kind: %q. Valores: fork, child, side, spec-draft ou spec-impl.",
		CLIErrorSessionsKindOnlyList:          "--kind só vale para sessions list e prune",
		CLIErrorSessionsRewindFlags:           "--sequence, --event e --exclude-target só valem para sessions rewind-plan e rewind",
		CLIErrorSessionsCompactFlags:          "--preserve-last e --max-prompt-chars só valem para sessions compact-plan",
		CLIErrorSessionsRmLocked:              "a sessão %s está em uso por outro processo",
		CLIErrorSessionsPruneNeedsCriteria:    "sessions prune exige --older-than ou --keep",
		CLIErrorSessionsPruneArgs:             "sessions prune não aceita argumentos posicionais",
		CLIErrorSessionsPruneFlags:            "--older-than, --keep e --dry-run só valem para sessions prune",
		CLIErrorSessionsOlderThanInvalid:      "valor inválido para --older-than: %q (use ex.: 7d, 2w, 24h)",
		CLIErrorUpdateTimeoutFormat:           "timeout de atualização inválido %q: use uma duração como 5s ou 750ms",
		CLIErrorUpdateTimeoutPositive:         "timeout de atualização inválido %q: o timeout precisa ser uma duração positiva",
		CLIErrorUpdateTargetEmpty:             "--target exige um valor não vazio",
		CLIErrorUsageUnknownFlag:              "flag usage desconhecida %q (as flags do relatório local ficam em qg usage report)",
		CLIErrorUsageUnexpectedArg:            "argumento usage inesperado %q (o relatório local fica em qg usage report)",
		CLIErrorUsageInvalidDate:              "valor inválido para %s: %q. Use YYYY-MM-DD ou RFC3339.",
		CLIErrorUsageSinceInvalid:             "valor inválido para --since: %q. Use YYYY-MM-DD.",
		CLIErrorChangesMessageCommitOnly:      "--message só vale para `qg changes commit`",
		CLIErrorChangesMessageAutoBoth:        "não dá para usar --message e --auto juntos",
		CLIErrorChangesDryRunOnly:             "--dry-run só vale para commit ou push",
		CLIErrorChangesAutoOnly:               "--auto só vale para commit, push ou pr",
		CLIErrorChangesBaseOnly:               "--base só vale para `qg changes inspect`",
		CLIErrorChangesRemoteForceOnly:        "--remote e --force só valem para push ou pr",
		CLIErrorChangesTitleOnlyPR:            "--title, --body, --fill e --draft só valem para `qg changes pr`",
		CLIErrorChangesYesOnly:                "--yes só vale para push ou pr",
		CLIErrorWorkflowsPositiveInt:          "%s %q inválido: use um inteiro positivo.",
		CLIErrorBackendsFlag:                  "flag backends desconhecida %q",
		CLIErrorBackendsDoctorFlag:            "flag backends doctor desconhecida %q",
		CLIErrorContextFlag:                   "flag context desconhecida %q",
		CLIErrorContextUnexpectedArg:          "argumento context inesperado %q",
		CLIErrorDistributionAddFlag:           "flag %s add desconhecida %q",
		CLIErrorPluginsInfoFlag:               "flag plugins info desconhecida %q",
		CLIErrorDistributionUnknownFlag:       "flag %s desconhecida %q",
		CLIErrorAppUnknownCommand:             "comando desconhecido %q\n",
		CLIErrorAppRunHelp:                    "Rode qg --help para ver o uso.",
		CLIErrorExecMCPNotConnectedMode:       "[qg] servidores MCP desta execução não conectados (%s): no modo %s as ferramentas MCP sem aprovação ficam ocultas; use --permission-mode unsafe ou --auto high para usá-las\n",
		CLIErrorExecMCPNotConnectedTools:      "[qg] servidores MCP desta execução não conectados (%s): --enabled-tools não inclui nenhuma ferramenta deles\n",
		CLIErrorExecMCPServerFailed:           "[qg] aviso: o servidor MCP %q desta execução não conectou: %s; a execução segue sem as ferramentas dele\n",
		CLIErrorExecSessionRecording:          "[qg] Aviso: a sessão não foi gravada por completo: %v\n",
		CLIErrorPluginActivation:              "[qg] Aviso: falha ao ativar plugin: %s\n",
		CLIErrorCronReschedule:                "aviso: não foi possível reagendar %s: %v\n",
		CLIErrorCronClaim:                     "aviso: não foi possível reservar a tarefa %s: %v\n",
		CLIErrorCronReread:                    "aviso: não foi possível reler a tarefa %s antes de salvar: %v\n",
		CLIErrorCronRecordRun:                 "aviso: falha ao registrar a execução de %s: %v\n",
		CLIErrorCronSaveState:                 "aviso: falha ao salvar o estado da tarefa %s: %v\n",
		CLIErrorCronUnknownSubcommand:         "Subcomando cron desconhecido: %s\n",
		CLIErrorCronAddFlag:                   "Flag desconhecida em cron add: %s\n",
		CLIErrorCronExtraArgs:                 "Argumentos extras inesperados: %s\n",
		CLIErrorCronUnknownRecipe:             "Receita %q desconhecida. Opções: %s\n",
		CLIErrorCronNeedsExpression:           "Falta a expressão cron (ex.: `qg cron add \"0 9 * * *\" --prompt ...`).",
		CLIErrorCronNeverFires:                "Esse agendamento nunca dispara.",
		CLIErrorCronNeedsID:                   "Informe o id.",
		CLIErrorCronUsage:                     "Uso: qg cron <add|list|rm|pause|resume|run> ...",
		CLIErrorCronRunFlag:                   "Flag desconhecida em cron run: %s\n",
		CLIErrorDaemonUnknownSubcommand:       "subcomando desconhecido do daemon %q\n",
		CLIErrorFFmpegNotFound:                "ffmpeg não encontrado. %s.",
		CLIErrorBrowserOpen:                   "não foi possível abrir o navegador (%v); abra o link acima manualmente\n",
		CLIErrorMCPApprovePrompt:              "Aprovar o servidor MCP %s do projeto %s?%s\n",
		CLIErrorMCPApproveConfirm:             "Confirmar [s/N]: ",
		CLIErrorAccountDirKept:                "[qg] %s\n[qg] A pasta da conta foi mantida. Para tentar de novo: %s\n",
		CLIErrorProviderPlanHint:              "Para usar o plano (conta) em vez de chave, use `qg providers connect codex-agent` / `claude-agent` / `grok-agent` / `antigravity-agent` / `devin-agent` (o `/connect` no TUI também faz).\n",
		CLIErrorProviderEnvOverride:           "Atenção: %s=%s está definido e tem prioridade sobre o config.json, então %s continua sendo o provedor ativo até você remover %s.\n",
		CLIErrorProviderKeyDelete:             "aviso: não foi possível apagar a chave de API guardada, que continua no cofre de credenciais. Detalhe: %v\n",
		CLIErrorProviderOAuthDelete:           "aviso: não foi possível apagar o login OAuth, que continua guardado. Rode `qg auth logout %s`. Detalhe: %v\n",
		CLIErrorProviderOAuthMove:             "aviso: não foi possível mover o login OAuth para o novo nome, e o perfil %s fica sem login. Rode `qg login --oauth %s --base-url <url>` e `qg auth logout %s`. Detalhe: %v\n",
		CLIErrorAPIKeyArgvWarning:             "aviso: --api-key deixa a chave no histórico do shell e na lista de processos; prefira QG_API_KEY ou --api-key-stdin.",
		CLIErrorAPIKeyPrompt:                  "Chave de API: ",
		CLIErrorSandboxUnavailable:            "Ambiente isolado indisponível: os comandos rodam sem isolamento nativo. Rode `qg doctor` para ver como resolver.",
		CLIErrorSandboxWindowsNoSetup:         "Sandbox do Windows sem setup: o isolamento completo está desligado. Fora do modo unsafe, comandos de shell só rodam depois de aprovação; sem aprovação, ficam bloqueados. No modo unsafe, eles rodam sem essa aprovação e sem isolamento de rede. Rode `qg sandbox setup` em um terminal de administrador (elevado) para ativar o isolamento total.",
		CLIErrorStatuslineProjectIgnored:      "Statusline: o comando de statusline do projeto (.qg/config.json) foi ignorado — comandos externos só valem na config do usuário.",
		CLIErrorProvidersProjectIgnored:       "Provedores: os provedores do projeto (.qg/config.json) que definem baseURL próprio foram ignorados (%s) — rode `qg trust` para liberar.",
		CLIErrorUpdateNotActive:               "[qg] a atualização para %s não ficou ativa. Abrindo a versão atual.\n",
		CLIErrorUpdateNoticeFailed:            "[qg] Não foi possível exibir o aviso de atualização. Iniciando a versão atual.\n",
		CLIErrorUpdateInstallFailed:           "[qg] Não foi possível atualizar: %s. Iniciando a versão atual.\n",
		CLIErrorWarningPrefix:                 "aviso:",
		CLIErrorAuthLoginRemoved:              "`qg auth login` não existe: para conectar um provedor com chave de API, rode `qg providers connect <provedor>`; para o Quebra Galho, rode `qg login` para salvar uma chave de API (%s também valem no ambiente), depois rode `qg setup qg` (veja `qg setup --help`)",
		CLIErrorSessionParentNotFound:         "Sessão QG pai não encontrada: %s",
		CLIErrorSessionInvalidID:              "id de sessão qg inválido %s",
		CLIExecUnsafeSkip:                     "Permissões sem confirmação ativas nesta execução (--dangerously-skip-permissions): os comandos rodam sem isolamento e com acesso total ao computador.",
		CLIExecUnsafeAutoHigh:                 "Permissões sem confirmação ativas nesta execução (--auto high): os comandos rodam sem isolamento e com acesso total ao computador.",
		CLIExecUnsafePermissionMode:           "Permissões sem confirmação ativas nesta execução (--permission-mode unsafe): os comandos rodam sem isolamento e com acesso total ao computador.",
		CLIExecRunCancelledSignal:             "execução cancelada por sinal",
		CLIExecRunStoppedUnfinished:           "execução parada com trabalho inacabado",
		CLIExecResponseCutOff:                 "A resposta foi cortada no limite de tokens de saída e pode estar incompleta. Aumente o máximo de tokens de saída do modelo ou peça ao qg para continuar.",
		CLIExecResponseWithheld:               "A resposta foi retida ou cortada pelo filtro de conteúdo do provedor e pode estar incompleta.",
		CLIExecNoProvider:                     "Nenhum provedor configurado. Defina %s no ambiente ou rode `qg login`, depois rode `qg setup qg` (veja `qg setup --help`), ou adicione .qg/config.json.",
		CLIExecKeyEnvHint:                     "QG_API_KEY (ou QUEBRAGALHO_API_KEY)",
		CLIExecScratchOne:                     "Esta execução deixou %s arquivo temporário sem rastrear no git: %s. Revise antes de fazer commit.",
		CLIExecScratchOther:                   "Esta execução deixou %s arquivos temporários sem rastrear no git: %s. Revise antes de fazer commit.",
		CLIExecPermissionPrompt:               "requer aprovação",
		CLIExecPermissionAllowed:              "permitida",
		CLIExecPermissionDenied:               "negada",
		CLIExecPermissionCancelled:            "cancelada",
		CLIExecJudgeAllowed:                   "liberado pelo juiz (%s)",
		CLIExecWarningPrefix:                  "[qg] Aviso: %s\n",
		AgentPermissionReading:                "Ler %s exige acesso fora da pasta de trabalho.",
		AgentPermissionWriting:                "Escrever em %s exige acesso fora da pasta de trabalho. Use /add-dir ou --add-dir para permitir escrita lá.",
		AgentPermissionNetwork:                "O acesso à rede precisa de aprovação.",
		AgentPermissionSandboxRequired:        "Este comando precisa rodar fora do ambiente isolado.",
		AgentPermissionSandboxEscalated:       "Este comando precisa rodar fora do ambiente isolado.",
		AgentPermissionSandboxLimited:         "O ambiente isolado esconde o estado global do sistema, então este comando precisa rodar fora dele.",
		AgentPermissionWorkspaceWrite:         "A escrita na pasta de trabalho é permitida.",
		AgentPermissionDestructive:            "Comando destrutivo precisa de aprovação.",
		AgentPermissionAdditional:             "O agente está pedindo permissões adicionais.",
		AgentPermissionToolApproval:           "Ferramenta precisa de aprovação prévia.",
		AgentPermissionCancelledTUI:           "cancelado na TUI",
		AgentPermissionRunSuperseded:          "execução substituída",
		AgentPermissionPromptUnavailable:      "pedido indisponível",
		AgentPermissionRunCancelled:           "execução cancelada",
		AgentPermissionHookBlocked:            "bloqueado pelo hook beforeTool",
		CLIErrorAppNoSessionToResume:          "nenhuma sessão do qg disponível para retomar",
		CLIErrorAppInvalidSession:             "sessão do qg inválida: %s",
		CLIErrorAppSessionNotFound:            "sessão do qg não encontrada: %s",
		CLIErrorAppSessionNotResumable:        "sessão do qg não pode ser retomada: %s",
		CLIErrorAppContinueOneID:              "--continue aceita um único id de sessão",
		CLIErrorAppResumeOneID:                "--resume aceita um único id de sessão",
		CLIErrorAppInvalidSessionID:           "id de sessão inválido %q: use qg --continue <id> com o id mostrado em \"Para continuar\"",
		CLIErrorAppReasoningNeedsLevel:        "--reasoning-effort exige um nível (auto, low, medium, high, xhigh, max)",
		CLIErrorAuthStorageInvalid:            "QG_OAUTH_STORAGE inválido: %q (valores aceitos: file, encrypted-file, keyring)",
		CLIErrorResolveWorkspaceErr:           "não foi possível resolver a pasta de trabalho: %w",
		CLIErrorMCPOAuthNotDeclared:           "Servidor MCP %q não declara auth: \"oauth\"",
		CLIErrorDevinMultiAccounts:            "contas múltiplas ainda não são suportadas para o Devin",
		CLIErrorMultiAccounts:                 "contas múltiplas ainda não são suportadas para %s",
		CLIErrorProviderConfigInvalid:         "config inválida em %s: %w",
		CLIErrorOAuthExpired:                  "o login OAuth de %s expirou ou não pôde ser renovado; rode %s de novo. Detalhe: %s",
		CLIErrorOAuthOldRejected:              "%w: o login antigo de %q não é mais aceito. Reconecte com uma chave de API: `%s`",
		CLIErrorOAuthBoundOther:               "o login OAuth de %q só vale para %q, mas o perfil aponta para %q; o token não foi enviado. Rode %s de novo, corrija o baseURL do perfil ou remova o login com `qg auth logout %s`",
		CLIErrorOAuthAccountNoLogin:           "%w: o perfil %s usa login com a conta e não tem login salvo; rode %s",
		CLIErrorOAuthAccountRead:              "não foi possível ler o login com a conta de %s: %s",
		CLIErrorOAuthNameExists:               "já existe um login OAuth chamado %s",
		CLIErrorProviderProfileNotFound:       "provedor %q não encontrado",
		CLIErrorSpecialistListArgs:            "specialist list não aceita argumentos posicionais",
		CLIErrorSpecialistPathArgs:            "specialist path não aceita argumentos posicionais",
		CLIErrorSpecialistEditor:              "não foi possível abrir o editor. Detalhe: %w",
		CLIErrorModelNotConversation:          "%s não é um modelo de conversa (tipo %s); escolha um modelo da lista do /model",
		CLIErrorChangesCheckRemote:            "não foi possível verificar se %s já existe no remoto %s: %w",
		CLIErrorChangesInspectTree:            "falha ao inspecionar a árvore de trabalho: %w",
		CLIErrorChangesUncommittedChanges:     "há mudanças sem commit; faça commit ou stash antes de publicar a partir da branch padrão",
		CLIErrorChangesRemoteNoBranches:       "o remoto %s ainda não tem branches; publique a branch padrão inicial primeiro com --yes (`qg changes push --yes`) e use auto-branch nos próximos",
		CLIErrorChangesAheadUnknown:           "não deu para saber se HEAD está à frente de %s/%s: %w; atualize a branch de rastreamento do remoto primeiro",
		CLIErrorChangesNothingToPublish:       "nada para publicar: HEAD não está à frente de %s/%s; faça commit do seu trabalho antes de publicar",
		CLIErrorChangesRestoreRef:             "não foi possível resolver a referência de restauração para %s/%s: %w",
		CLIErrorChangesInspectFails:           "falha ao inspecionar mudanças: %w",
		CLIErrorChangesRestoreKept:            "falha ao restaurar a branch padrão %s para %s após auto-branch: %w; a branch gerada %s foi preservada porque a branch padrão mudou ao mesmo tempo",
		CLIErrorChangesRestoreRollback:        "falha ao restaurar a branch padrão %s para %s após auto-branch: %w; o rollback de %s também falhou: %v",
		CLIErrorChangesRestoreBranch:          "falha ao restaurar a branch padrão %s para %s após auto-branch: %w",
		CLIErrorUnknownAreaFlag:               "flag %s desconhecida %q",
		CLIErrorFlagNeedsValue:                "%s precisa de um valor",
		CLIErrorHooksFlagIn:                   "flag desconhecida em hooks %s: %q",
		CLIErrorObservabilitySearchFlag:       "flag de busca desconhecida %q",
		CLIErrorRepoInfoFlag:                  "Flag repo-info desconhecida: %s",
		CLIErrorUnexpectedAreaArg:             "argumento %s inesperado %q",
		CLIErrorSpecialistNeedsName:           "%s precisa do nome do especialista",
		CLIErrorSpecialistLocation:            "--location precisa ser user ou project",
		CLIErrorSpecialistEditorEnv:           "VISUAL ou EDITOR precisa estar definido para editar especialistas",
		CLIErrorSkillDuplicateWarning:         "aviso: skill duplicada %q: usando %s, ignorando %s\n",
		CLIErrorHooksAddRequires:              "qg hooks add exige %s",
		CLIErrorWorktreeNameTwice:             "nome da worktree informado mais de uma vez",
		CLIErrorAppContinueEmptyID:            "--continue com = exige um id (sem = usa a mais recente)",
		CLIErrorAppResumeEmptyID:              "--resume com = exige um id (sem = abre a lista)",
		CLIErrorAppModelNeedsID:               "--model exige o id de um modelo (veja qg models)",
		CLIErrorAppThemeNeedsValue:            "--theme exige um valor (auto ou um nome de tema; tente --theme auto)",
		CLIErrorAppWorktreeEmptyName:          "--worktree= exige um nome (sem = gera um nome automaticamente)",
		CLIErrorAppWorktreeDirNeedsPath:       "--worktree-dir exige um caminho de pasta",
		CLIErrorWorktreeDirRequiresWorktree:   "--worktree-dir exige -w ou --worktree",
		CLIErrorProviderCheckNoActive:         "nenhum provedor ativo configurado",
		CLIErrorProviderAPINeedsKey:           "o provedor %s precisa de chave de API",
		CLIErrorProviderAPINeedsKeySet:        "o provedor %s precisa de chave de API; defina %s",
		CLIErrorProviderCheckNext:             "%s\npróximo: %s",
		CLIErrorProviderCheckMissingKeyNext:   "defina %s e rode de novo %s",
		CLIErrorAccountNoQGProvider:           "nenhum provedor Quebra Galho configurado: rode qg login (ou qg login --device)",
		CLIErrorDaemonReleaseProcess:          "liberar o processo do daemon: %w",
		CLIErrorDaemonReleaseProcessCleanup:   "liberar o processo do daemon: %w (falha na limpeza: %v)",
		CLIErrorDaemonStartTimeout:            "o daemon não subiu dentro do tempo limite",
		CLIErrorDaemonStartTimeoutCleanup:     "%w; falha na limpeza: %v",
		CLIErrorDaemonSeeLog:                  "%v; veja %s",
		CLIErrorUpdateStartupNoWrapper:        "instalação npm indisponível fora do wrapper",
		CLIErrorDaemonRemoteUnreachable:       "falha ao alcançar o daemon remoto em %s: %s",
		CLIErrorDaemonNotRunningStart:         "o qg daemon não está em execução (inicie com `qg daemon start`)",
		CLIErrorChangesCreateBranch:           "falha ao criar a branch: %w",
		CLIErrorChangesAutoNameFallback:       "Nome automático indisponível; usando nome padrão.",
		CLIErrorLoginCommandNotFound:          "comando %s não encontrado no PATH",
		CLIErrorAccountLoginNotDone:           "login de %s não concluído: %v",
		CLIErrorAccountLoginNotDoneMsg:        "login de %s não concluído: %s",
		CLIErrorAccountLoginCancelled:         "login cancelado",
		CLIErrorMCPNotReachable:               "Servidor MCP %s não está acessível",
		CLIErrorTUIModelIgnoredNoProvider:     "[qg] --model ignorado: nenhum provedor ativo ainda. Conclua a configuração inicial e rode de novo com -m",
		CLIErrorTUIModelIgnoredSetup:          "[qg] --model ignorado: o qg abre a configuração inicial primeiro. Conclua e rode de novo com -m",
		CLIErrorTUIModelIgnoredNoCredential:   "[qg] --model ignorado: o provedor %s está sem credencial e o qg abriu em %s\n",
		CLIErrorCronPlaintextWarning:          "Atenção: a mensagem fica salva em texto puro no disco; não coloque segredos.",
		CLIErrorAccountKeychainNote:           "Observação: no macOS o login do Claude também deixou uma entrada no Keychain, que não é removida.",
		CLIErrorLogoutDisconnectedNone:        "Já desconectado: nenhuma credencial Quebra Galho guardada.",
		CLIErrorLogoutDisconnected:            "Desconectado do Quebra Galho.",
		CLIErrorLogoutEnvStillActive:          "Atenção: %s continua definido no seu ambiente e segue ativo; remova-o para desconectar de vez.",
		CLIErrorMCPOAuthOpenURL:               "Abra esta URL no navegador para autorizar %s:\n\n  %s\n\nAguardando a confirmação da autorização...\n",
		CLIErrorLoginDeviceApprove:            "Aprove o acesso em:\n  %s\nCódigo: %s\n\nAguardando aprovação…\n",
		CLIErrorProviderOAuthOpenURL:          "Autorize o acesso em:\n  %s\n\nAguardando aprovação…\n",
		CLIErrorProviderRemoveNoneLeft:        "Não resta nenhum provedor — rode qg setup para adicionar um.",
	} {
		catalogs[PTBR][key] = text
	}
	for key, text := range map[Key]string{
		CLIErrorProviderOfficialAccountNoKey:  "%s uses the official client account: don't use --api-key or --api-key-stdin",
		CLIErrorProviderNotConnected:          "%s is not connected; nothing was removed",
		CLIErrorProviderNeedsBaseURL:          "%s needs --base-url <url> (e.g. https://gateway.example.com/v1)",
		CLIErrorAuthMethodOfficialOnly:        "--auth-method is only for the official client login (claude-agent, codex-agent, grok-agent, antigravity-agent, devin-agent)",
		CLIErrorBaseURLNotForOfficial:         "--base-url doesn't apply to %s: the official client uses its own address",
		CLIErrorBaseURLNotFor:                 "--base-url doesn't apply to %s; for another OpenAI-compatible endpoint use `qg providers connect custom --base-url <url>`",
		CLIErrorFFmpegBaseURLNeedsURL:         "--base-url needs a URL",
		CLIErrorContinueResumeInteractiveOnly: "--continue and --resume are only for the interactive TUI (no subcommand); for one-shot runs use `qg exec --resume`",
		CLIErrorModelRootInteractiveOnly:      "--model at the root is only for the interactive TUI; for one-shot runs use `qg exec -m <model>`",
		CLIErrorModelNotForOfficial:           "--model doesn't apply to %s: the model is chosen inside the official client",
		CLIErrorNoBrowserInteractiveOnly:      "--no-browser is only for the interactive TUI (see `qg login --help` for the login flag)",
		CLIErrorReasoningRootInteractiveOnly:  "--reasoning-effort at the root is only for the interactive TUI; for one-shot runs use `qg exec -r <level>`",
		CLIErrorWorktreeRootInteractiveOnly:   "--worktree and --worktree-dir at the root are only for the interactive TUI; for one-shot runs use `qg exec --worktree`",
		CLIErrorFFmpegRootNeedsDir:            "--root needs a directory",
		CLIErrorUpdateTargetWithApply:         "--target can't be combined with --apply; it only checks release artifacts for --check.",
		CLIErrorAPIKeyRequired:                "API key required: paste it when prompted or use --api-key-stdin",
		CLIErrorChangesLoadConfig:             "Couldn't load the configuration. Detail: %v",
		CLIErrorLoginOAuth:                    "Couldn't complete the OAuth login. Detail: %s",
		CLIErrorLoginDevice:                   "Couldn't complete the device login. Detail: %s",
		CLIErrorLogin:                         "Couldn't complete the login. Detail: %s",
		CLIErrorProviderConnect:               "Couldn't connect. Detail: %s",
		CLIErrorChangesCreateProvider:         "Couldn't create the provider. Detail: %v",
		CLIErrorChangesPush:                   "Couldn't push automatically. Detail: %v",
		CLIErrorChangesCommitMessage:          "Couldn't generate the commit message. Detail: %v",
		CLIErrorChangesInspect:                "Couldn't inspect the changes. Detail: %v",
		CLIErrorUpdateInstall:                 "Couldn't install the update. Detail: %s",
		CLIErrorResolveUserConfig:             "Couldn't resolve the user configuration. Detail: %s",
		CLIErrorResolveWorkspace:              "Couldn't resolve the working directory. Detail: %s",
		CLIErrorUpdateCheck:                   "Couldn't check for updates. Detail: %s",
		CLIErrorSpecialistSymlinkEdit:         "Can't edit a specialist that is a symlink: %s",
		CLIErrorSpecialistNeedsDescription:    "Specialist %q needs a description (--description).",
		CLIErrorUpdateNeedsOption:             "Pass --check to look for updates or --apply to install one (or use `qg upgrade`).",
		CLIErrorMCPConfirmClear:               "Pass --confirm to delete all persistent MCP permissions.",
		CLIErrorUpdateOnlyOne:                 "Pass only one of: --check or --apply.",
		CLIErrorMCPServerDisabled:             "MCP server %q is disabled",
		CLIErrorMCPServerNotConfigured:        "MCP server %q is not configured",
		CLIErrorMCPServerNotInUserConfig:      "MCP server %s is not configured in the user configuration",
		CLIErrorSessionNotFound:               "QG session not found: %s",
		CLIErrorAccountSystemRemove:           "the system account can't be removed",
		CLIErrorAccountSystemRename:           "the system account can't be renamed",
		CLIErrorAccountSystemLogin:            "the system account uses the client's default login; sign in with the official client itself",
		CLIErrorSessionNoCwd:                  "the session has no recorded working directory (cwd); files can't be restored",
		CLIErrorMCPApprovalCancelled:          "approval cancelled",
		CLIErrorCronListUnexpectedArg:         "unexpected argument in cron list: %q",
		CLIErrorTrustListUnexpectedArg:        "unexpected argument in trust list: %q",
		CLIErrorWorktreePathTwice:             "worktree path given more than once",
		CLIErrorChangesUnknown:                "unknown changes command %q",
		CLIErrorSessionsUnknown:               "unknown sessions command %q",
		CLIErrorSpecialistUnknown:             "unknown specialist command %q",
		CLIErrorUsageUnknown:                  "unknown usage command %q (the local report is in qg usage report)",
		CLIErrorWorktreesUnknown:              "unknown worktrees command %q",
		CLIErrorProviderConnectCancelled:      "connection cancelled; nothing was saved",
		CLIErrorDaemonAttachOneID:             "daemon attach takes exactly one <session> id",
		CLIErrorDaemonAttachNeedsID:           "daemon attach needs a <session> id",
		CLIErrorDaemonLinkNeeds:               "daemon link needs --remote, --repo and --id (or --show <file>)",
		CLIErrorDaemonRunNeedsPrompt:          "daemon run needs --prompt <text> or exec arguments",
		CLIErrorDaemonRunNeedsSession:         "daemon run needs --session <id>",
		CLIErrorDaemonServeRemoteNeedsAddr:    "daemon serve-remote needs --addr <host:port>",
		CLIErrorDaemonStatusArgs:              "daemon status takes no arguments",
		CLIErrorDaemonStopArgs:                "daemon stop takes no arguments",
		CLIErrorSpecialistNotFound:            "specialist not found: %s",
		CLIErrorSpecialistQGNotFound:          "QG specialist not found: %s",
		CLIErrorSearchNeedsTerm:               "a search term is required. Use `qg search <term>`.",
		CLIErrorDaemonLinkFlag:                "unknown flag %q for daemon link",
		CLIErrorDaemonServeRemoteFlag:         "unknown flag %q for daemon serve-remote",
		CLIErrorDaemonStartFlag:               "unknown flag %q for daemon start",
		CLIErrorCronFlag:                      "unknown flag in cron %s: %q",
		CLIErrorCronListFlag:                  "unknown flag in cron list: %q",
		CLIErrorTrustListFlag:                 "unknown flag in trust list: %q",
		CLIErrorTrustRemoveFlag:               "unknown flag in trust remove: %q",
		CLIErrorWorktreesReleaseFlag:          "unknown flag in worktrees release: %q",
		CLIErrorToolsListFlag:                 "unknown tools list flag %q",
		CLIErrorToolsMakeFlag:                 "unknown tools make flag %q",
		CLIErrorChangesNeedsTitle:             "pass --fill or --title to run without interaction",
		CLIErrorChangesNothingToCommit:        "nothing to commit",
		CLIErrorHookNotConfigured:             "no hook named %s configured in %s",
		CLIErrorProviderAccountsNoProfile:     "no profile for %s connected; run `qg providers connect %s` first",
		CLIErrorChangesNoProvider:             "no provider configured to generate the commit message",
		CLIErrorAccountNoAPIKey:               "no Quebra Galho API key: run qg login (or qg login --device, or export QG_API_KEY)",
		CLIErrorSpecialistInternalEdit:        "can't edit the built-in specialist %q: it's read-only. Create a user or project specialist with the same name.",
		CLIErrorToolsDirNotFound:              "couldn't find the tools directory",
		CLIErrorPluginsDirNotFound:            "couldn't find the plugins directory",
		CLIErrorSkillsDirNotFound:             "couldn't find the skills directory",
		CLIErrorPRRemoteEmpty:                 "can't open a pull request on remote %s, which is still empty; push the default branch first",
		CLIErrorFFmpegUnknownOption:           "unknown option for qg ffmpeg: %s",
		CLIErrorPluginRemoveJSON:              "plugin remove doesn't accept --json",
		CLIErrorProviderNotInCatalog:          "provider %q is not in the catalog; see `qg providers catalog`",
		CLIErrorAuthResetConfirm:              "qg auth reset deletes all stored OAuth logins and shared MCP tokens; run it again with --confirm to confirm",
		CLIErrorMCPNoTerminal:                 "no interactive terminal: use --yes to approve",
		CLIErrorSessionsListArgs:              "sessions list takes no positional arguments",
		CLIErrorSkillNotFound:                 "skill %q not found",
		CLIErrorSkillRemoveJSON:               "skill remove doesn't accept --json",
		CLIErrorHooksUnknown:                  "unknown hooks subcommand %q",
		CLIErrorHooksRequired:                 "hooks subcommand required. Use `qg hooks list`.",
		CLIErrorMCPUnknown:                    "unknown mcp subcommand %q",
		CLIErrorMCPRequired:                   "mcp subcommand required. Use `qg mcp permissions list`.",
		CLIErrorMCPPermissionsUnknown:         "unknown mcp permissions subcommand %q",
		CLIErrorMCPPermissionsRequired:        "mcp permissions subcommand required. Use `qg mcp permissions list`.",
		CLIErrorMCPToolsUnknown:               "unknown mcp tools subcommand %q",
		CLIErrorMCPToolsRequired:              "mcp tools subcommand required. Use `qg mcp tools list`.",
		CLIErrorPluginsUnknown:                "unknown plugins subcommand %q",
		CLIErrorPluginsRequired:               "plugins subcommand required. Use `qg plugins list`.",
		CLIErrorSkillsUnknown:                 "unknown skills subcommand %q",
		CLIErrorToolsUnknown:                  "unknown tools subcommand %q",
		CLIErrorToolsRequired:                 "tools subcommand required. Use `qg tools make <name>` or `qg tools list`.",
		CLIErrorToolsMakeOneName:              "tools make takes a single tool name",
		CLIErrorContinueResumeBoth:            "use --continue or --resume, not both",
		CLIErrorUsageScope:                    "invalid value for --scope: %q. Use user or key.",
		CLIErrorWorktreesReleaseNeedsPath:     "worktrees release needs the worktree path",
		CLIErrorFFmpegUsage:                   "usage: qg ffmpeg [status|download]",
		CLIErrorAccountsAddUsage:              "usage: qg providers accounts add <catalog-id> <name> [--no-login]",
		CLIErrorAccountsListUsage:             "usage: qg providers accounts list [<catalog-id>] [--json]",
		CLIErrorAccountsLoginUsage:            "usage: qg providers accounts login <catalog-id> <account>",
		CLIErrorAccountsRemoveUsage:           "usage: qg providers accounts remove <catalog-id> <account> [--yes]",
		CLIErrorAccountsRenameUsage:           "usage: qg providers accounts rename <catalog-id> <account> <new-name>",
		CLIErrorAccountsUseUsage:              "usage: qg providers accounts use <catalog-id> <account|system>",
		CLIErrorFlagRequiresValue:             "%s requires a value",
		CLIErrorSessionsNeedsID:               "%s needs a session id",
		CLIErrorDistributionAddSource:         "%s add takes a single source (git URL or path)",
		CLIErrorPluginsInfoOneID:              "plugins info takes a single id",
		CLIErrorDistributionOneName:           "%s takes a single name",
		CLIErrorHooksEventInvalid:             "invalid value for --event: %q; valid values: beforeTool, afterTool, sessionStart, sessionEnd, specialistStart, specialistStop, permissionRequest, askUser",
		CLIErrorObservabilityInvalidInt:       "invalid %s %q. Expected a non-negative integer.",
		CLIErrorProviderConnectUsage:          "usage: qg providers connect <catalog> [flags] (see `qg providers catalog`)",
		CLIErrorAPIKeyBothFlags:               "use --api-key or --api-key-stdin, not both",
		CLIErrorSessionsKindInvalid:           "invalid value for --kind: %q. Values: fork, child, side, spec-draft or spec-impl.",
		CLIErrorSessionsKindOnlyList:          "--kind is only valid for sessions list and prune",
		CLIErrorSessionsRewindFlags:           "--sequence, --event and --exclude-target are only valid for sessions rewind-plan and rewind",
		CLIErrorSessionsCompactFlags:          "--preserve-last and --max-prompt-chars are only valid for sessions compact-plan",
		CLIErrorSessionsRmLocked:              "session %s is in use by another process",
		CLIErrorSessionsPruneNeedsCriteria:    "sessions prune requires --older-than or --keep",
		CLIErrorSessionsPruneArgs:             "sessions prune takes no positional arguments",
		CLIErrorSessionsPruneFlags:            "--older-than, --keep and --dry-run are only valid for sessions prune",
		CLIErrorSessionsOlderThanInvalid:      "invalid --older-than value: %q (use e.g. 7d, 2w, 24h)",
		CLIErrorUpdateTimeoutFormat:           "invalid update timeout %q: use a duration such as 5s or 750ms",
		CLIErrorUpdateTimeoutPositive:         "invalid update timeout %q: the timeout must be a positive duration",
		CLIErrorUpdateTargetEmpty:             "--target needs a non-empty value",
		CLIErrorUsageUnknownFlag:              "unknown usage flag %q (the local report flags are in qg usage report)",
		CLIErrorUsageUnexpectedArg:            "unexpected usage argument %q (the local report flags are in qg usage report)",
		CLIErrorUsageInvalidDate:              "invalid value for %s: %q. Use YYYY-MM-DD or RFC3339.",
		CLIErrorUsageSinceInvalid:             "invalid value for --since: %q. Use YYYY-MM-DD.",
		CLIErrorChangesMessageCommitOnly:      "--message is only valid for `qg changes commit`",
		CLIErrorChangesMessageAutoBoth:        "can't use --message and --auto together",
		CLIErrorChangesDryRunOnly:             "--dry-run is only valid for commit or push",
		CLIErrorChangesAutoOnly:               "--auto is only valid for commit, push or pr",
		CLIErrorChangesBaseOnly:               "--base is only valid for `qg changes inspect`",
		CLIErrorChangesRemoteForceOnly:        "--remote and --force are only valid for push or pr",
		CLIErrorChangesTitleOnlyPR:            "--title, --body, --fill and --draft are only valid for `qg changes pr`",
		CLIErrorChangesYesOnly:                "--yes is only valid for push or pr",
		CLIErrorWorkflowsPositiveInt:          "%s %q is invalid: use a positive integer.",
		CLIErrorBackendsFlag:                  "unknown backends flag %q",
		CLIErrorBackendsDoctorFlag:            "unknown backends doctor flag %q",
		CLIErrorContextFlag:                   "unknown context flag %q",
		CLIErrorContextUnexpectedArg:          "unexpected context argument %q",
		CLIErrorDistributionAddFlag:           "unknown %s add flag %q",
		CLIErrorPluginsInfoFlag:               "unknown plugins info flag %q",
		CLIErrorDistributionUnknownFlag:       "unknown %s flag %q",
		CLIErrorAppUnknownCommand:             "unknown command %q\n",
		CLIErrorAppRunHelp:                    "Run qg --help to see usage.",
		CLIErrorExecMCPNotConnectedMode:       "[qg] this run's MCP servers not connected (%s): in %s mode MCP tools without approval stay hidden; use --permission-mode unsafe or --auto high to use them\n",
		CLIErrorExecMCPNotConnectedTools:      "[qg] this run's MCP servers not connected (%s): --enabled-tools includes none of their tools\n",
		CLIErrorExecMCPServerFailed:           "[qg] warning: this run's MCP server %q didn't connect: %s; the run continues without its tools\n",
		CLIErrorExecSessionRecording:          "[qg] Warning: session not fully recorded: %v\n",
		CLIErrorPluginActivation:              "[qg] Warning: plugin activation failed: %s\n",
		CLIErrorCronReschedule:                "warning: couldn't reschedule %s: %v\n",
		CLIErrorCronClaim:                     "warning: couldn't claim job %s: %v\n",
		CLIErrorCronReread:                    "warning: couldn't re-read job %s before saving: %v\n",
		CLIErrorCronRecordRun:                 "warning: failed to record the run of %s: %v\n",
		CLIErrorCronSaveState:                 "warning: failed to save job state for %s: %v\n",
		CLIErrorCronUnknownSubcommand:         "Unknown cron subcommand: %s\n",
		CLIErrorCronAddFlag:                   "Unknown flag in cron add: %s\n",
		CLIErrorCronExtraArgs:                 "Unexpected extra arguments: %s\n",
		CLIErrorCronUnknownRecipe:             "Unknown recipe %q. Options: %s\n",
		CLIErrorCronNeedsExpression:           "Missing cron expression (e.g. `qg cron add \"0 9 * * *\" --prompt ...`).",
		CLIErrorCronNeverFires:                "That schedule never fires.",
		CLIErrorCronNeedsID:                   "Pass the id.",
		CLIErrorCronUsage:                     "Usage: qg cron <add|list|rm|pause|resume|run> ...",
		CLIErrorCronRunFlag:                   "Unknown flag in cron run: %s\n",
		CLIErrorDaemonUnknownSubcommand:       "unknown daemon subcommand %q\n",
		CLIErrorFFmpegNotFound:                "ffmpeg not found. %s.",
		CLIErrorBrowserOpen:                   "couldn't open the browser (%v); open the link above manually\n",
		CLIErrorMCPApprovePrompt:              "Approve MCP server %s from project %s?%s\n",
		CLIErrorMCPApproveConfirm:             "Confirm [y/N]: ",
		CLIErrorAccountDirKept:                "[qg] %s\n[qg] The account directory was kept. To try again: %s\n",
		CLIErrorProviderPlanHint:              "To use the plan (account) instead of a key, use `qg providers connect codex-agent` / `claude-agent` / `grok-agent` / `antigravity-agent` / `devin-agent` (the TUI's `/connect` does too).\n",
		CLIErrorProviderEnvOverride:           "Note: %s=%s is set and takes precedence over config.json, so %s stays the active provider until you remove %s.\n",
		CLIErrorProviderKeyDelete:             "warning: couldn't delete the stored API key, which is still in the credential store. Detail: %v\n",
		CLIErrorProviderOAuthDelete:           "warning: couldn't delete the OAuth login, which is still stored. Run `qg auth logout %s`. Detail: %v\n",
		CLIErrorProviderOAuthMove:             "warning: couldn't move the OAuth login to the new name, and profile %s has no login. Run `qg login --oauth %s --base-url <url>` and `qg auth logout %s`. Detail: %v\n",
		CLIErrorAPIKeyArgvWarning:             "warning: --api-key leaves the key in shell history and the process list; prefer QG_API_KEY or --api-key-stdin.",
		CLIErrorAPIKeyPrompt:                  "API key: ",
		CLIErrorSandboxUnavailable:            "Sandbox unavailable: commands run without native isolation. Run `qg doctor` to see how to fix it.",
		CLIErrorSandboxWindowsNoSetup:         "Windows sandbox not set up: full isolation is off. Outside unsafe mode, shell commands only run after approval; without it, they're blocked. In unsafe mode, they run without that approval and without network isolation. Run `qg sandbox setup` in an elevated (administrator) terminal to turn on full isolation.",
		CLIErrorStatuslineProjectIgnored:      "Statusline: the project statusline command (.qg/config.json) was ignored — external commands only count from the user config.",
		CLIErrorProvidersProjectIgnored:       "Providers: project providers (.qg/config.json) with their own baseURL were ignored (%s) — run `qg trust` to allow them.",
		CLIErrorUpdateNotActive:               "[qg] the update to %s didn't become active. Opening the current version.\n",
		CLIErrorUpdateNoticeFailed:            "[qg] Couldn't show the update notice. Starting the current version.\n",
		CLIErrorUpdateInstallFailed:           "[qg] Couldn't update: %s. Starting the current version.\n",
		CLIErrorWarningPrefix:                 "warning:",
		CLIErrorAuthLoginRemoved:              "`qg auth login` doesn't exist: to connect a provider with an API key, run `qg providers connect <provider>`; for Quebra Galho, run `qg login` to save an API key (%s also work in the environment), then run `qg setup qg` (see `qg setup --help`)",
		CLIErrorSessionParentNotFound:         "QG parent session not found: %s",
		CLIErrorSessionInvalidID:              "invalid qg session id %s",
		CLIExecUnsafeSkip:                     "Unsafe permissions are active for this run because --dangerously-skip-permissions was passed.",
		CLIExecUnsafeAutoHigh:                 "Unsafe permissions are active for this run because --auto high was passed.",
		CLIExecUnsafePermissionMode:           "Unsafe permissions are active for this run because --permission-mode unsafe was passed.",
		CLIExecRunCancelledSignal:             "run cancelled by signal",
		CLIExecRunStoppedUnfinished:           "run stopped with work unfinished",
		CLIExecResponseCutOff:                 "Response was cut off at the output token limit and may be incomplete. Raise the model's max output tokens or ask qg to continue.",
		CLIExecResponseWithheld:               "Response was withheld or cut by the provider's content filter and may be incomplete.",
		CLIExecNoProvider:                     "No provider configured. Set %s in your environment or run `qg login`, then run `qg setup qg` (see `qg setup --help`), or add .qg/config.json.",
		CLIExecKeyEnvHint:                     "QG_API_KEY (or QUEBRAGALHO_API_KEY)",
		CLIExecScratchOne:                     "This run left %s new scratch/debug-like file untracked in git: %s. Review before committing/staging.",
		CLIExecScratchOther:                   "This run left %s new scratch/debug-like files untracked in git: %s. Review before committing/staging.",
		CLIExecPermissionPrompt:               "requires approval",
		CLIExecPermissionAllowed:              "allowed",
		CLIExecPermissionDenied:               "denied",
		CLIExecPermissionCancelled:            "cancelled",
		CLIExecJudgeAllowed:                   "allowed by the judge (%s)",
		CLIExecWarningPrefix:                  "[qg] Warning: %s\n",
		AgentPermissionReading:                "Reading %s requires access outside the workspace.",
		AgentPermissionWriting:                "Writing to %s requires access outside the workspace. Use /add-dir or --add-dir to allow writes there.",
		AgentPermissionNetwork:                "network access requires approval",
		AgentPermissionSandboxRequired:        "This command needs to run outside the sandbox.",
		AgentPermissionSandboxEscalated:       "unsandboxed shell command requires approval",
		AgentPermissionSandboxLimited:         "sandbox output is limited to the sandbox PID namespace; host/global state requires approval",
		AgentPermissionWorkspaceWrite:         "workspace write is allowed",
		AgentPermissionDestructive:            "destructive shell command requires approval",
		AgentPermissionAdditional:             "The agent is requesting additional permissions.",
		AgentPermissionToolApproval:           "tool requires approval before execution",
		AgentPermissionCancelledTUI:           "cancelled in TUI",
		AgentPermissionRunSuperseded:          "run superseded",
		AgentPermissionPromptUnavailable:      "permission prompt unavailable",
		AgentPermissionRunCancelled:           "run cancelled",
		AgentPermissionHookBlocked:            "blocked by a beforeTool hook",
		CLIErrorAppNoSessionToResume:          "no qg session available to resume",
		CLIErrorAppInvalidSession:             "invalid qg session: %s",
		CLIErrorAppSessionNotFound:            "qg session not found: %s",
		CLIErrorAppSessionNotResumable:        "qg session can't be resumed: %s",
		CLIErrorAppContinueOneID:              "--continue takes a single session id",
		CLIErrorAppResumeOneID:                "--resume takes a single session id",
		CLIErrorAppInvalidSessionID:           "invalid session id %q: use qg --continue <id> with the id shown in \"To continue\"",
		CLIErrorAppReasoningNeedsLevel:        "--reasoning-effort needs a level (auto, low, medium, high, xhigh, max)",
		CLIErrorAuthStorageInvalid:            "invalid QG_OAUTH_STORAGE: %q (valid values: file, encrypted-file, keyring)",
		CLIErrorResolveWorkspaceErr:           "couldn't resolve the working directory: %w",
		CLIErrorMCPOAuthNotDeclared:           "MCP server %q doesn't declare auth: \"oauth\"",
		CLIErrorDevinMultiAccounts:            "multiple accounts aren't supported for Devin yet",
		CLIErrorMultiAccounts:                 "multiple accounts aren't supported for %s yet",
		CLIErrorProviderConfigInvalid:         "invalid config in %s: %w",
		CLIErrorOAuthExpired:                  "the OAuth login for %s expired or couldn't be renewed; run %s again. Detail: %s",
		CLIErrorOAuthOldRejected:              "%w: the old login for %q is no longer accepted. Reconnect with an API key: `%s`",
		CLIErrorOAuthBoundOther:               "the OAuth login for %q only works for %q, but the profile points to %q; the token wasn't sent. Run %s again, fix the profile's baseURL, or remove the login with `qg auth logout %s`",
		CLIErrorOAuthAccountNoLogin:           "%w: profile %s uses account login and has no saved login; run %s",
		CLIErrorOAuthAccountRead:              "couldn't read the account login for %s: %s",
		CLIErrorOAuthNameExists:               "an OAuth login named %s already exists",
		CLIErrorProviderProfileNotFound:       "provider %q not found",
		CLIErrorSpecialistListArgs:            "specialist list takes no positional arguments",
		CLIErrorSpecialistPathArgs:            "specialist path takes no positional arguments",
		CLIErrorSpecialistEditor:              "couldn't open the editor. Detail: %w",
		CLIErrorModelNotConversation:          "%s is not a conversation model (type %s); choose one from the /model list",
		CLIErrorChangesCheckRemote:            "couldn't check whether %s exists on remote %s: %w",
		CLIErrorChangesInspectTree:            "failed to inspect the working tree: %w",
		CLIErrorChangesUncommittedChanges:     "there are uncommitted changes; commit or stash them before publishing from the default branch",
		CLIErrorChangesRemoteNoBranches:       "remote %s has no branches yet; publish the initial default branch first with --yes (`qg changes push --yes`) and use auto-branch next time",
		CLIErrorChangesAheadUnknown:           "couldn't tell whether HEAD is ahead of %s/%s: %w; update the remote tracking branch first",
		CLIErrorChangesNothingToPublish:       "nothing to publish: HEAD isn't ahead of %s/%s; commit your work before publishing",
		CLIErrorChangesRestoreRef:             "couldn't resolve the restore ref for %s/%s: %w",
		CLIErrorChangesInspectFails:           "failed to inspect changes: %w",
		CLIErrorChangesRestoreKept:            "failed to restore default branch %s to %s after auto-branch: %w; the generated branch %s was kept because the default branch changed at the same time",
		CLIErrorChangesRestoreRollback:        "failed to restore default branch %s to %s after auto-branch: %w; rolling back %s also failed: %v",
		CLIErrorChangesRestoreBranch:          "failed to restore default branch %s to %s after auto-branch: %w",
		CLIErrorUnknownAreaFlag:               "unknown %s flag %q",
		CLIErrorFlagNeedsValue:                "%s needs a value",
		CLIErrorHooksFlagIn:                   "unknown flag in hooks %s: %q",
		CLIErrorObservabilitySearchFlag:       "unknown search flag %q",
		CLIErrorRepoInfoFlag:                  "unknown repo-info flag: %s",
		CLIErrorUnexpectedAreaArg:             "unexpected %s argument %q",
		CLIErrorSpecialistNeedsName:           "%s needs the specialist name",
		CLIErrorSpecialistLocation:            "--location must be user or project",
		CLIErrorSpecialistEditorEnv:           "VISUAL or EDITOR must be set to edit specialists",
		CLIErrorSkillDuplicateWarning:         "warning: duplicate skill %q: using %s, ignoring %s\n",
		CLIErrorHooksAddRequires:              "qg hooks add requires %s",
		CLIErrorWorktreeNameTwice:             "worktree name given more than once",
		CLIErrorAppContinueEmptyID:            "--continue= needs an id (without =, it uses the most recent session)",
		CLIErrorAppResumeEmptyID:              "--resume= needs an id (without =, it opens the session picker)",
		CLIErrorAppModelNeedsID:               "--model needs a model id (see qg models)",
		CLIErrorAppThemeNeedsValue:            "--theme needs a value (auto or a theme name; try --theme auto)",
		CLIErrorAppWorktreeEmptyName:          "--worktree= requires a name (without =, a name is generated automatically)",
		CLIErrorAppWorktreeDirNeedsPath:       "--worktree-dir requires a directory path",
		CLIErrorWorktreeDirRequiresWorktree:   "--worktree-dir requires -w or --worktree",
		CLIErrorProviderCheckNoActive:         "no active provider configured",
		CLIErrorProviderAPINeedsKey:           "provider %s needs an API key",
		CLIErrorProviderAPINeedsKeySet:        "provider %s needs an API key; set %s",
		CLIErrorProviderCheckNext:             "%s\nnext: %s",
		CLIErrorProviderCheckMissingKeyNext:   "set %s and rerun %s",
		CLIErrorAccountNoQGProvider:           "no Quebra Galho provider configured: run qg login (or qg login --device)",
		CLIErrorDaemonReleaseProcess:          "release the daemon process: %w",
		CLIErrorDaemonReleaseProcessCleanup:   "release the daemon process: %w (cleanup failed: %v)",
		CLIErrorDaemonStartTimeout:            "the daemon didn't come up within the time limit",
		CLIErrorDaemonStartTimeoutCleanup:     "%w; cleanup failed: %v",
		CLIErrorDaemonSeeLog:                  "%v; see %s",
		CLIErrorUpdateStartupNoWrapper:        "npm install unavailable outside the wrapper",
		CLIErrorDaemonRemoteUnreachable:       "couldn't reach the remote daemon at %s: %s",
		CLIErrorDaemonNotRunningStart:         "the qg daemon isn't running (start it with `qg daemon start`)",
		CLIErrorChangesCreateBranch:           "failed to create the branch: %w",
		CLIErrorChangesAutoNameFallback:       "Automatic name unavailable; using the default name.",
		CLIErrorLoginCommandNotFound:          "command %s not found in PATH",
		CLIErrorAccountLoginNotDone:           "login for %s didn't complete: %v",
		CLIErrorAccountLoginNotDoneMsg:        "login for %s didn't complete: %s",
		CLIErrorAccountLoginCancelled:         "login cancelled",
		CLIErrorMCPNotReachable:               "MCP server %s is not reachable",
		CLIErrorTUIModelIgnoredNoProvider:     "[qg] --model ignored: no active provider yet. Finish the initial setup and rerun with -m",
		CLIErrorTUIModelIgnoredSetup:          "[qg] --model ignored: qg opens the initial setup first. Finish it and rerun with -m",
		CLIErrorTUIModelIgnoredNoCredential:   "[qg] --model ignored: provider %s has no credential and qg opened with %s\n",
		CLIErrorCronPlaintextWarning:          "Warning: the message is stored in plain text on disk; don't put secrets in it.",
		CLIErrorAccountKeychainNote:           "Note: on macOS, Claude's login also left an entry in the Keychain, which isn't removed.",
		CLIErrorLogoutDisconnectedNone:        "Already logged out: no Quebra Galho credentials stored.",
		CLIErrorLogoutDisconnected:            "Logged out of Quebra Galho.",
		CLIErrorLogoutEnvStillActive:          "Warning: %s is still set in your environment and remains active; remove it to fully disconnect.",
		CLIErrorMCPOAuthOpenURL:               "Open this URL in your browser to authorize %s:\n\n  %s\n\nWaiting for authorization...\n",
		CLIErrorLoginDeviceApprove:            "Approve access at:\n  %s\nCode: %s\n\nWaiting for approval…\n",
		CLIErrorProviderOAuthOpenURL:          "Authorize access at:\n  %s\n\nWaiting for approval…\n",
		CLIErrorProviderRemoveNoneLeft:        "No providers left — run qg setup to add one.",
	} {
		catalogs[EN][key] = text
	}
}
