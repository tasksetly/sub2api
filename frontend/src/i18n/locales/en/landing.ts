export default {
  batchImageGuide: {
    title: 'Batch Image Generation',
    description: 'Submit multiple prompts in one job and download the generated images when complete'
  },
  // Home Page
  home: {
    seoTitle: 'Unified AI API Gateway',
    viewDocs: 'View Documentation',
    docs: 'Docs',
    quickstart: 'Quickstart',
    browseModels: 'Browse models',
    switchToLight: 'Switch to Light Mode',
    switchToDark: 'Switch to Dark Mode',
    dashboard: 'Dashboard',
    login: 'Login',
    getStarted: 'Sign Up and Get Started',
    createAccount: 'Create an account',
    goToDashboard: 'Go to Dashboard',
    // User-focused value proposition
    heroSubtitle: 'API access for AI coding tools and compatible clients.',
    heroDescription: 'Create an API key, copy a current model ID, and send a request using the quickstart. After a successful response, check calls, cost and quota in the console.',
    tags: {
      subscriptionToApi: 'Codex CLI API Access',
      stickySession: 'View available model catalog',
      realtimeBilling: 'View model and channel pricing'
    },
    // Pain points section
    painPoints: {
      title: 'Common AI API workflow challenges',
      items: {
        expensive: {
          title: 'Fragmented provider access',
          desc: 'Managing separate credentials and billing across AI providers'
        },
        complex: {
          title: 'Scattered API keys',
          desc: 'Keeping track of keys and access across different platforms'
        },
        unstable: {
          title: 'Hard-to-manage limits',
          desc: 'Understanding provider limits and keeping requests moving'
        },
        noControl: {
          title: 'Limited usage visibility',
          desc: 'Reviewing spend and managing team usage across providers'
        }
      }
    },
    // Solutions section
    solutions: {
      title: 'Simplify your AI API workflow',
      subtitle: 'Bring supported providers, keys, and usage controls together in one place'
    },
    howItWorks: {
      title: 'Get started in three steps',
      steps: {
        account: { title: 'Create your account', description: 'Register and review the providers and access available to you.' },
        key: { title: 'Create an API key', description: 'Set up a key and the usage limits available for your account.' },
        integrate: { title: 'Connect your app', description: 'Use the documented API endpoint and supported model identifiers in your client.' }
      }
    },
    fit: {
      title: 'Who is Sub2API for?',
      description: 'For developers and teams that want to manage access to configured AI providers through a unified API gateway.'
    },
    pricing: {
      title: 'How pricing works',
      description: 'Available plans, model rates, and billing options are shown in your account. Review the applicable pricing before making a purchase.'
    },
    features: {
      unifiedGateway: 'Connect your client',
      unifiedGatewayDesc: 'Create an API key in the console and configure your AI coding tool or compatible client.',
      multiAccount: 'Try a documented request',
      multiAccountDesc: 'The quickstart includes Anthropic Messages and OpenAI Chat Completions examples. Choose a model and group that support the interface.',
      balanceQuota: 'Check calls, cost and quota',
      balanceQuotaDesc: 'After a successful request, return to the console to review usage records, cost and quota.'
    },
    // Comparison section
    comparison: {
      title: 'Manage AI API access in one place',
      headers: {
        feature: 'Comparison',
        official: 'Official Subscriptions',
        us: 'Our Platform'
      },
      items: {
        pricing: {
          feature: 'Pricing',
          official: 'Fixed monthly fee, pay even if unused',
          us: 'Usage-based billing, subject to your plan and provider pricing'
        },
        models: {
          feature: 'Model Selection',
          official: 'Single provider only',
          us: 'Choose currently available models'
        },
        management: {
          feature: 'Account Management',
          official: 'Manage each service separately',
          us: 'Unified key, one dashboard'
        },
        stability: {
          feature: 'Stability',
          official: 'Single account rate limits',
          us: 'Choose an available channel as needed'
        },
        control: {
          feature: 'Usage Control',
          official: 'Not available',
          us: 'Quotas & detailed analytics'
        }
      }
    },
    providers: {
      title: 'Connect to supported AI providers',
      description: 'A unified API for the providers enabled on your account',
      supported: 'Supported',
      soon: 'Soon',
      claude: 'Claude',
      gemini: 'Gemini',
      antigravity: 'Antigravity',
      more: 'More'
    },
    // CTA section
    cta: {
      title: 'Ready to Get Started?',
      description: 'Sign up, create an API key, and start using seamless AI access with usage-based billing',
      button: 'Sign Up Now'
    },
    friendLinks: {
      title: 'Friend Links'
    },
    footer: {
      allRightsReserved: 'All rights reserved.',
      legal: 'Legal',
      contact: 'Contact',
      refundPolicyTitle: 'Refund policy',
      refundPolicy: 'Unused balance may be refunded. The used portion is not refundable.',
      privacyStatementTitle: 'Privacy',
      privacyStatement: 'Tasksetly does not retain user data.'
    }
  },

  // Key Usage Query Page
  keyUsage: {
    title: 'API Key Usage',
    subtitle: 'Enter your API Key to view real-time spending and usage status',
    placeholder: 'sk-ant-mirror-xxxxxxxxxxxx',
    query: 'Query',
    querying: 'Querying...',
    privacyNote: 'Your Key is processed locally in the browser and will not be stored',
    dateRange: 'Date Range:',
    dateRangeToday: 'Today',
    dateRange7d: '7 Days',
    dateRange30d: '30 Days',
    dateRange90d: '90 Days',
    dateRangeCustom: 'Custom',
    apply: 'Apply',
    used: 'Used',
    detailInfo: 'Detail Information',
    tokenStats: 'Token Statistics',
    dailyDetail: 'Daily Detail',
    modelStats: 'Model Usage Statistics',
    // Table headers
    date: 'Date',
    model: 'Model',
    requests: 'Requests',
    inputTokens: 'Input Tokens',
    outputTokens: 'Output Tokens',
    cacheCreationTokens: 'Cache Creation',
    cacheReadTokens: 'Cache Read',
    cacheWriteTokens: 'Cache Write',
    totalTokens: 'Total Tokens',
    cost: 'Cost',
    // Status
    quotaMode: 'Key Quota Mode',
    walletBalance: 'Wallet Balance',
    // Ring card titles
    totalQuota: 'Total Quota',
    limit5h: '5-Hour Limit',
    limitDaily: 'Daily Limit',
    limit7d: '7-Day Limit',
    limitWeekly: 'Weekly Limit',
    limitMonthly: 'Monthly Limit',
    // Detail rows
    remainingQuota: 'Remaining Quota',
    expiresAt: 'Expires At',
    todayExpires: '(expires today)',
    daysLeft: '({days} days)',
    usedQuota: 'Used Quota',
    resetNow: 'Resetting soon',
    subscriptionType: 'Subscription Type',
    billingType: 'Billing Type',
    subscriptionExpires: 'Subscription Expires',
    // Usage stat cells
    todayRequests: 'Today Requests',
    todayInputTokens: 'Today Input',
    todayOutputTokens: 'Today Output',
    todayTokens: 'Today Tokens',
    todayCacheCreation: 'Today Cache Creation',
    todayCacheRead: 'Today Cache Read',
    todayCost: 'Today Cost',
    rpmTpm: 'RPM / TPM',
    totalRequests: 'Total Requests',
    totalInputTokens: 'Total Input',
    totalOutputTokens: 'Total Output',
    totalTokensLabel: 'Total Tokens',
    totalCacheCreation: 'Total Cache Creation',
    totalCacheRead: 'Total Cache Read',
    totalCost: 'Total Cost',
    avgDuration: 'Avg Duration',
    // Messages
    enterApiKey: 'Please enter an API Key',
    querySuccess: 'Query successful',
    queryFailed: 'Query failed',
    queryFailedRetry: 'Query failed, please try again later',
    noDailyUsage: 'No daily usage data',
  },

  // Setup Wizard
  setup: {
    title: 'Sub2API Setup',
    description: 'Configure your Sub2API instance',
    database: {
      title: 'Database Configuration',
      description: 'Connect to your PostgreSQL database',
      host: 'Host',
      port: 'Port',
      username: 'Username',
      password: 'Password',
      databaseName: 'Database Name',
      sslMode: 'SSL Mode',
      passwordPlaceholder: 'Password',
      ssl: {
        disable: 'Disable',
        require: 'Require',
        verifyCa: 'Verify CA',
        verifyFull: 'Verify Full'
      }
    },
    redis: {
      title: 'Redis Configuration',
      description: 'Connect to your Redis server',
      host: 'Host',
      port: 'Port',
      username: 'Username (optional)',
      password: 'Password (optional)',
      database: 'Database',
      usernamePlaceholder: 'Leave empty for default user',
      passwordPlaceholder: 'Password',
      enableTls: 'Enable TLS',
      enableTlsHint: 'Use TLS when connecting to Redis (public CA certs)'
    },
    admin: {
      title: 'Admin Account',
      description: 'Create your administrator account',
      email: 'Email',
      password: 'Password',
      confirmPassword: 'Confirm Password',
      passwordPlaceholder: 'Min 8 characters',
      confirmPasswordPlaceholder: 'Confirm password',
      passwordMismatch: 'Passwords do not match'
    },
    ready: {
      title: 'Ready to Install',
      description: 'Review your configuration and complete setup',
      database: 'Database',
      redis: 'Redis',
      adminEmail: 'Admin Email'
    },
    status: {
      testing: 'Testing...',
      success: 'Connection Successful',
      testConnection: 'Test Connection',
      installing: 'Installing...',
      completeInstallation: 'Complete Installation',
      completed: 'Installation completed!',
      redirecting: 'Redirecting to login page...',
      restarting: 'Service is restarting, please wait...',
      timeout: 'Service restart is taking longer than expected. Please refresh the page manually.'
    }
  },

  // Common
}
