/** @type {import('tailwindcss').Config} */
module.exports = {
  darkMode: 'class',
  content: ['./web/templates/**/*.html'],
  theme: {
    extend: {
      colors: {
        primary: '#007bff',
        secondary: '#6c757d',
        success: '#28a745',
        danger: '#dc3545',
        warning: '#ffc107',
      },
    },
  },
  plugins: [],
};
