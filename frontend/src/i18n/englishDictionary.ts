import admin from '../locales/admin'
import appearance from '../locales/appearance'
import core from '../locales/core'
import shells from '../locales/shells'
import studios from '../locales/studios'

const dictionaries: Record<string, string> = {
  ...core,
  ...appearance,
  ...shells,
  ...studios,
  ...admin,
}

export default dictionaries
