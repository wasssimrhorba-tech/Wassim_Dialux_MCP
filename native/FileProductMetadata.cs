using System.Windows.Media;
using Dial.Dialux.PluginTypes.Interfaces;
using Dial.Dialux.ProductData.LuminaireDataInterfaces;

// STF/IES inputs supply manufacturer text and no vendor-logo artwork.
internal sealed class FileProductMetadata : ILuminaireProductDataSource
{
    public string GetProductDisplayNameFromManufName(string manufName, int lcid, PlugInType piType) => manufName;
    public ImageSource? GetVendorIconFromLuminaire(ILuminaireType luminaire) => null;
    public ImageSource? GetVendorIconFromLamp(ILampType lamp) => null;
    public ImageSource? GetVendorIconFromManufacturerName(string manufacturer, int lcid, PlugInType plugInType) => null;
}
