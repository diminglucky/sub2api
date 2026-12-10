/** @type {import('tailwindcss').Config} */
export default {
  content: ['./index.html', './src/**/*.{vue,js,ts,jsx,tsx}'],
  darkMode: 'class',
  theme: {
    extend: {
      colors: {
        // 主强调色 - 暖橙色系
        primary: {
          50: '#fff7f2',
          100: '#ffeadf',
          200: '#ffd0b8',
          300: '#ffae82',
          400: '#ff8448',
          500: '#fb6415',
          600: '#e8530b',
          700: '#c0410b',
          800: '#98340f',
          900: '#7a2e10',
          950: '#421506'
        },
        // 辅助色 - 暖灰中性色
        accent: {
          50: '#fcfaf7',
          100: '#f6f0ea',
          200: '#eadfd4',
          300: '#d8c7b8',
          400: '#b7a393',
          500: '#937e6e',
          600: '#746256',
          700: '#594c44',
          800: '#413833',
          900: '#2a2522',
          950: '#171513'
        },
        // 深色模式背景 - 暖黑
        dark: {
          50: '#faf7f4',
          100: '#f3ede7',
          200: '#e5d9cf',
          300: '#cdbdaf',
          400: '#ab9787',
          500: '#857265',
          600: '#66564d',
          700: '#4b403a',
          800: '#302a26',
          900: '#211d1a',
          950: '#12100f'
        }
      },      fontFamily: {
        sans: [
          'Bricolage Grotesque',
          'system-ui',
          '-apple-system',
          'BlinkMacSystemFont',
          'Segoe UI',
          'Roboto',
          'Helvetica Neue',
          'Arial',
          'PingFang SC',
          'Hiragino Sans GB',
          'Microsoft YaHei',
          'sans-serif'
        ],
        mono: ['ui-monospace', 'SFMono-Regular', 'Menlo', 'Monaco', 'Consolas', 'monospace']
      },
      boxShadow: {
        glass: '0 8px 32px rgba(0, 0, 0, 0.08)',
        'glass-sm': '0 4px 16px rgba(0, 0, 0, 0.06)',
        glow: '0 0 20px rgba(251, 100, 21, 0.24)',
        'glow-lg': '0 0 40px rgba(251, 100, 21, 0.32)',
        card: '0 1px 3px rgba(0, 0, 0, 0.04), 0 1px 2px rgba(0, 0, 0, 0.06)',
        'card-hover': '0 10px 40px rgba(0, 0, 0, 0.08)',
        'inner-glow': 'inset 0 1px 0 rgba(255, 255, 255, 0.1)'
      },
      backgroundImage: {
        'gradient-radial': 'radial-gradient(var(--tw-gradient-stops))',
        'gradient-primary': 'linear-gradient(135deg, #fb6415 0%, #e8530b 100%)',
        'gradient-dark': 'linear-gradient(135deg, #302a26 0%, #12100f 100%)',
        'gradient-glass':
          'linear-gradient(135deg, rgba(255,255,255,0.1) 0%, rgba(255,255,255,0.05) 100%)',
        'mesh-gradient':
          'radial-gradient(at 40% 20%, rgba(251, 100, 21, 0.12) 0px, transparent 50%), radial-gradient(at 80% 0%, rgba(76, 102, 255, 0.08) 0px, transparent 50%), radial-gradient(at 0% 50%, rgba(251, 100, 21, 0.08) 0px, transparent 50%)'
      },
      animation: {
        'fade-in': 'fadeIn 0.3s ease-out',
        'slide-up': 'slideUp 0.3s ease-out',
        'slide-down': 'slideDown 0.3s ease-out',
        'slide-in-right': 'slideInRight 0.3s ease-out',
        'scale-in': 'scaleIn 0.2s ease-out',
        'pulse-slow': 'pulse 3s cubic-bezier(0.4, 0, 0.6, 1) infinite',
        shimmer: 'shimmer 2s linear infinite',
        glow: 'glow 2s ease-in-out infinite alternate'
      },
      keyframes: {
        fadeIn: {
          '0%': { opacity: '0' },
          '100%': { opacity: '1' }
        },
        slideUp: {
          '0%': { opacity: '0', transform: 'translateY(10px)' },
          '100%': { opacity: '1', transform: 'translateY(0)' }
        },
        slideDown: {
          '0%': { opacity: '0', transform: 'translateY(-10px)' },
          '100%': { opacity: '1', transform: 'translateY(0)' }
        },
        slideInRight: {
          '0%': { opacity: '0', transform: 'translateX(20px)' },
          '100%': { opacity: '1', transform: 'translateX(0)' }
        },
        scaleIn: {
          '0%': { opacity: '0', transform: 'scale(0.95)' },
          '100%': { opacity: '1', transform: 'scale(1)' }
        },
        shimmer: {
          '0%': { backgroundPosition: '-200% 0' },
          '100%': { backgroundPosition: '200% 0' }
        },
        glow: {
          '0%': { boxShadow: '0 0 20px rgba(251, 100, 21, 0.2)' },
          '100%': { boxShadow: '0 0 30px rgba(251, 100, 21, 0.34)' }
        }
      },
      backdropBlur: {
        xs: '2px'
      },
      borderRadius: {
        '4xl': '2rem'
      }
    }
  },
  plugins: []
}



