<?xml version="1.0" encoding="UTF-8"?>
<!-- saxon-he -it -xsl:solution.xsl input=<absolute input path> part=<1|2> -->
<xsl:stylesheet version="3.0"
    xmlns:xsl="http://www.w3.org/1999/XSL/Transform"
    xmlns:xs="http://www.w3.org/2001/XMLSchema"
    exclude-result-prefixes="xs">

  <xsl:output method="text"/>

  <xsl:param name="input" as="xs:string" required="yes"/>
  <xsl:param name="part" as="xs:string" select="'1'"/>

  <!-- Plain text in, no XML wrapper: one string per line. -->
  <xsl:variable name="lines" as="xs:string*" select="unparsed-text-lines($input)"/>

  <xsl:template name="xsl:initial-template">
    <xsl:value-of select="'Received ' || count($lines) || ' lines of input for part ' || $part"/>
    <xsl:text>&#10;</xsl:text>
  </xsl:template>

</xsl:stylesheet>
